package tray

import (
	"fmt"
	"strings"
	"sync"

	"github.com/developer/wltrbar/internal/icons"
	"github.com/godbus/dbus/v5"
)

// Manager hosts the StatusNotifier tray. All UI changes are delivered through the Post function
// so that the UI stays single-threaded.
type Manager struct {
	conn    *dbus.Conn
	watcher *Watcher
	post    func(func())
	items   map[string]*Item
	mu      sync.Mutex

	OnAdd    func(id string)
	OnRemove func(id string)
	OnIcon   func(id string, data []byte, w, h int)
}

// NewManager claims the watcher names and registers as host. post must run the func on the UI thread.
func NewManager(conn *dbus.Conn, post func(func())) (*Manager, error) {
	watcher, err := NewWatcher(conn)
	if err != nil {
		return nil, fmt.Errorf("failed to create watcher: %w", err)
	}
	m := &Manager{conn: conn, watcher: watcher, post: post, items: map[string]*Item{}}
	watcher.OnRegister = m.onRegister
	watcher.OnRemove = m.onRemove
	watcher.RegisterStatusNotifierHost(dbus.Sender(conn.Names()[0]), "wltrbar")

	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
	); err != nil {
		return nil, err
	}
	for _, iface := range itemIfaces {
		if err := conn.AddMatchSignal(dbus.WithMatchInterface(iface)); err != nil {
			return nil, err
		}
	}
	go m.handleSignals()
	return m, nil
}

func (m *Manager) handleSignals() {
	ch := make(chan *dbus.Signal, 16)
	m.conn.Signal(ch)
	for sig := range ch {
		if isIconSignal(sig.Name) {
			go m.refreshIcon(sig.Sender, sig.Path)
			continue
		}
		if sig.Name == "org.freedesktop.DBus.NameOwnerChanged" && len(sig.Body) >= 3 {
			name, _ := sig.Body[0].(string)
			newOwner, _ := sig.Body[2].(string)
			if name != "" && newOwner == "" {
				m.watcher.NameLost(name)
			}
		}
	}
}

func (m *Manager) onRegister(service string) {
	go func() {
		item := NewItem(service)
		_ = item.Refresh(m.conn)
		m.mu.Lock()
		m.items[service] = item
		m.mu.Unlock()
		data, w, h := item.icon()
		m.post(func() {
			if m.OnAdd != nil {
				m.OnAdd(service)
			}
			if data != nil && m.OnIcon != nil {
				m.OnIcon(service, data, w, h)
			}
		})
	}()
}

var itemIfaces = []string{"org.kde.StatusNotifierItem", "org.freedesktop.StatusNotifierItem"}

func isIconSignal(name string) bool {
	for _, iface := range itemIfaces {
		switch strings.TrimPrefix(name, iface+".") {
		case "NewIcon", "NewAttentionIcon", "NewStatus":
			if strings.HasPrefix(name, iface+".") {
				return true
			}
		}
	}
	return false
}

// icon returns the icon to show for the current status as premultiplied native ARGB32.
func (it *Item) icon() (data []byte, w, h int) {
	name, pixmaps := it.IconName, it.IconPixmap
	if it.Status == "NeedsAttention" && (it.AttentionIconName != "" || len(it.AttentionIconPixmap) > 0) {
		name, pixmaps = it.AttentionIconName, it.AttentionIconPixmap
	}
	if data, w, h = ARGBNative(pixmaps, 22); data == nil && name != "" {
		if ic := icons.ByName(name, 22); ic != nil {
			data, w, h = ic.Data, ic.W, ic.H
		}
	}
	return
}

func (m *Manager) refreshIcon(sender string, path dbus.ObjectPath) {
	var found *Item
	m.mu.Lock()
	for _, it := range m.items {
		if it.Path != path {
			continue
		}
		if it.Bus == sender {
			found = it
			break
		}
		if !strings.HasPrefix(it.Bus, ":") {
			var owner string
			if m.conn.BusObject().Call("org.freedesktop.DBus.GetNameOwner", 0, it.Bus).Store(&owner) == nil && owner == sender {
				found = it
				break
			}
		}
	}
	m.mu.Unlock()
	if found == nil || found.Refresh(m.conn) != nil {
		return
	}
	data, w, h := found.icon()
	if data == nil {
		return
	}
	id := found.Service
	m.post(func() {
		if m.OnIcon != nil {
			m.OnIcon(id, data, w, h)
		}
	})
}

func (m *Manager) onRemove(service string) {
	m.mu.Lock()
	delete(m.items, service)
	m.mu.Unlock()
	m.post(func() {
		if m.OnRemove != nil {
			m.OnRemove(service)
		}
	})
}

// ARGBNative picks the best pixmap and converts it to premultiplied native-endian ARGB32.
func ARGBNative(pixmaps []Pixmap, size int) (out []byte, w, h int) {
	best := -1
	for i, p := range pixmaps {
		if best < 0 ||
			(pixmaps[best].Width < size && p.Width > pixmaps[best].Width) ||
			(p.Width >= size && p.Width < pixmaps[best].Width) {
			best = i
		}
	}
	if best < 0 {
		return nil, 0, 0
	}
	p := pixmaps[best]
	out = make([]byte, p.Width*p.Height*4)
	for i := 0; i < p.Width*p.Height; i++ {
		a, r, g, b := uint32(p.Data[i*4]), uint32(p.Data[i*4+1]), uint32(p.Data[i*4+2]), uint32(p.Data[i*4+3])
		out[i*4], out[i*4+1], out[i*4+2], out[i*4+3] = byte(b*a/255), byte(g*a/255), byte(r*a/255), byte(a)
	}
	return out, p.Width, p.Height
}

func (m *Manager) item(id string) (*Item, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	it, ok := m.items[id]
	if !ok {
		return nil, fmt.Errorf("item not found: %s", id)
	}
	return it, nil
}

// HandleClick activates an item. It returns false when the caller should show the item's dbusmenu instead.
func (m *Manager) HandleClick(id string, x, y int32) (menu bool, err error) {
	it, err := m.item(id)
	if err != nil {
		return false, err
	}
	if it.IsAppIndicator() && it.HasMenu() {
		return true, nil
	}
	if it.IsAppIndicator() {
		return false, it.ContextMenu(m.conn, x, y)
	}
	if err = it.Activate(m.conn, x, y); err != nil && it.HasMenu() {
		return true, nil
	}
	return false, err
}

// HandleRightClick reports whether the dbusmenu should be shown; otherwise ContextMenu was sent to the item.
func (m *Manager) HandleRightClick(id string, x, y int32) (menu bool, err error) {
	it, err := m.item(id)
	if err != nil {
		return false, err
	}
	if it.HasMenu() {
		return true, nil
	}
	return false, it.ContextMenu(m.conn, x, y)
}

func (m *Manager) Menu(id string) (*MenuNode, error) {
	it, err := m.item(id)
	if err != nil {
		return nil, err
	}
	return it.FetchMenu(m.conn)
}

func (m *Manager) MenuClick(id string, node int32) error {
	it, err := m.item(id)
	if err != nil {
		return err
	}
	return it.MenuEvent(m.conn, node)
}

func (m *Manager) Close() { m.watcher.Close() }
