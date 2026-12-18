// Package tray implements the StatusNotifierItem (SNI) system tray via D-Bus.
package tray

import (
	"image"
	"image/color"
	"strings"

	"github.com/godbus/dbus/v5"
)

// Pixmap is one image of an IconPixmap list: ARGB32 in network byte order
type Pixmap struct {
	Width  int
	Height int
	Data   []byte
}

// Item represents a StatusNotifierItem
type Item struct {
	Service    string // as registered: bus name + object path
	Bus        string
	Path       dbus.ObjectPath
	Iface      string // org.kde.StatusNotifierItem
	Category   string
	ID         string
	Title      string
	Status     string // Passive, Active or NeedsAttention
	IconName   string
	IconPixmap []Pixmap
	Menu       dbus.ObjectPath
}

// NewItem creates a new Item from a registered service string
func NewItem(service string) *Item {
	return &Item{
		Service: service,
		Bus:     ItemBus(service),
		Path:    ItemPath(service),
		Iface:   "org.kde.StatusNotifierItem",
	}
}

// Refresh fetches the current properties from the D-Bus service
func (it *Item) Refresh(conn *dbus.Conn) error {
	propsObj := conn.Object(it.Bus, it.Path)
	var props map[string]dbus.Variant
	err := propsObj.Call("org.freedesktop.DBus.Properties.GetAll", 0, it.Iface).Store(&props)
	if err != nil {
		return err
	}
	it.applyProperties(props)
	return nil
}

func (it *Item) applyProperties(values map[string]dbus.Variant) {
	var v dbus.Variant
	var ok bool

	if v, ok = values["Category"]; ok {
		it.Category, _ = v.Value().(string)
	}
	if v, ok = values["Id"]; ok {
		it.ID, _ = v.Value().(string)
	}
	if v, ok = values["Title"]; ok {
		it.Title, _ = v.Value().(string)
	}
	if v, ok = values["Status"]; ok {
		it.Status, _ = v.Value().(string)
	}
	if v, ok = values["IconName"]; ok {
		it.IconName, _ = v.Value().(string)
	}
	if v, ok = values["IconPixmap"]; ok {
		it.IconPixmap = decodePixmaps(v.Value())
	}
	if v, ok = values["Menu"]; ok {
		it.Menu, _ = v.Value().(dbus.ObjectPath)
	}
}

// decodePixmaps decodes a(iiay); some items send the sizes as other integer types
func decodePixmaps(value any) (pixmaps []Pixmap) {
	var list []any
	var fields []any
	var ok bool
	var p Pixmap

	switch typed := value.(type) {
	case [][]any:
		for _, s := range typed {
			list = append(list, s)
		}
	case []any:
		list = typed
	}

	for _, entry := range list {
		if fields, ok = entry.([]any); !ok || len(fields) != 3 {
			continue
		}
		p = Pixmap{Width: toInt(fields[0]), Height: toInt(fields[1])}
		p.Data, _ = fields[2].([]byte)
		if p.Width > 0 && p.Height > 0 && len(p.Data) >= p.Width*p.Height*4 {
			pixmaps = append(pixmaps, p)
		}
	}
	return
}

func toInt(value any) int {
	switch n := value.(type) {
	case int32:
		return int(n)
	case int64:
		return int(n)
	case uint32:
		return int(n)
	case int:
		return n
	case int16:
		return int(n)
	}
	return 0
}

// Image converts the ARGB32 network byte order pixels to NRGBA
func (p Pixmap) Image() (img *image.NRGBA) {
	var o int
	img = image.NewNRGBA(image.Rect(0, 0, p.Width, p.Height))
	for i := 0; i < p.Width*p.Height; i++ {
		o = i * 4
		img.SetNRGBA(i%p.Width, i/p.Width, color.NRGBA{
			R: p.Data[o+1],
			G: p.Data[o+2],
			B: p.Data[o+3],
			A: p.Data[o],
		})
	}
	return
}

// BestPixmap returns the smallest image of at least size, else the largest
func BestPixmap(pixmaps []Pixmap, size int) (img *image.NRGBA) {
	var best int
	best = -1
	for i, p := range pixmaps {
		if best < 0 ||
			(pixmaps[best].Width < size && p.Width > pixmaps[best].Width) ||
			(p.Width >= size && p.Width < pixmaps[best].Width) {
			best = i
		}
	}
	if best < 0 {
		return nil
	}
	return pixmaps[best].Image()
}

// Activate sends the Activate signal to the item
func (it *Item) Activate(conn *dbus.Conn, x, y int32) error {
	obj := conn.Object(it.Bus, it.Path)
	call := obj.Call(it.Iface+".Activate", 0, x, y)
	return call.Err
}

// ContextMenu sends the ContextMenu signal to the item
func (it *Item) ContextMenu(conn *dbus.Conn, x, y int32) error {
	obj := conn.Object(it.Bus, it.Path)
	call := obj.Call(it.Iface+".ContextMenu", 0, x, y)
	return call.Err
}

// Scroll sends the Scroll signal to the item
func (it *Item) Scroll(conn *dbus.Conn, delta int32, orientation string) error {
	obj := conn.Object(it.Bus, it.Path)
	call := obj.Call(it.Iface+".Scroll", 0, delta, orientation)
	return call.Err
}

// SecondaryActivate sends the SecondaryActivate signal to the item
func (it *Item) SecondaryActivate(conn *dbus.Conn, x, y int32) error {
	obj := conn.Object(it.Bus, it.Path)
	call := obj.Call(it.Iface+".SecondaryActivate", 0, x, y)
	return call.Err
}

// IsAppIndicator reports a libappindicator/ayatana item
func (it *Item) IsAppIndicator() bool {
	return strings.HasPrefix(string(it.Path), "/org/ayatana/NotificationItem") ||
		strings.HasPrefix(string(it.Path), "/org/canonical/NotificationItem")
}
