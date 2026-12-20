package tray

import (
	"fmt"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const menuIface = "com.canonical.dbusmenu"

type MenuNode struct {
	ID          int32
	Label       string
	Separator   bool
	Enabled     bool
	Toggle      string // "", "checkmark" or "radio"
	ToggleState int32
	HasChildren bool
	Children    []*MenuNode
}

func (it *Item) HasMenu() bool { return it.Menu != "" && it.Menu != "/NO_DBUSMENU" }

func (it *Item) FetchMenu(conn *dbus.Conn) (*MenuNode, error) {
	if !it.HasMenu() {
		return nil, fmt.Errorf("item has no dbusmenu")
	}
	obj := conn.Object(it.Bus, it.Menu)
	obj.Call(menuIface+".AboutToShow", 0, int32(0))
	call := obj.Call(menuIface+".GetLayout", 0, int32(0), int32(-1), []string{})
	if call.Err != nil {
		return nil, call.Err
	}
	if len(call.Body) < 2 {
		return nil, fmt.Errorf("bad GetLayout reply")
	}
	root := parseMenuNode(call.Body[1])
	if root == nil {
		return nil, fmt.Errorf("bad GetLayout layout")
	}
	return root, nil
}

func (it *Item) MenuEvent(conn *dbus.Conn, id int32) error {
	obj := conn.Object(it.Bus, it.Menu)
	return obj.Call(menuIface+".Event", 0, id, "clicked", dbus.MakeVariant(int32(0)), uint32(time.Now().Unix())).Err
}

func parseMenuNode(value any) *MenuNode {
	if v, ok := value.(dbus.Variant); ok {
		value = v.Value()
	}
	fields, ok := value.([]any)
	if !ok || len(fields) != 3 {
		return nil
	}
	id, ok := fields[0].(int32)
	if !ok {
		return nil
	}
	props, _ := fields[1].(map[string]dbus.Variant)
	n := &MenuNode{ID: id, Enabled: true}
	if v, ok := props["label"]; ok {
		s, _ := v.Value().(string)
		n.Label = cleanLabel(s)
	}
	if v, ok := props["type"]; ok {
		s, _ := v.Value().(string)
		n.Separator = s == "separator"
	}
	if v, ok := props["enabled"]; ok {
		n.Enabled, _ = v.Value().(bool)
	}
	visible := true
	if v, ok := props["visible"]; ok {
		visible, _ = v.Value().(bool)
	}
	if v, ok := props["toggle-type"]; ok {
		n.Toggle, _ = v.Value().(string)
	}
	if v, ok := props["toggle-state"]; ok {
		n.ToggleState = int32(toInt(v.Value()))
	}
	if v, ok := props["children-display"]; ok {
		s, _ := v.Value().(string)
		n.HasChildren = s == "submenu"
	}
	children, _ := fields[2].([]dbus.Variant)
	for _, c := range children {
		if child := parseMenuNode(c); child != nil {
			n.Children = append(n.Children, child)
		}
	}
	if len(n.Children) > 0 {
		n.HasChildren = true
	}
	if !visible {
		return nil
	}
	return n
}

// cleanLabel strips dbusmenu mnemonics: "_File" becomes "File", "__" becomes "_"
func cleanLabel(s string) string {
	var b strings.Builder
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		if r[i] == '_' {
			if i+1 < len(r) && r[i+1] == '_' {
				b.WriteRune('_')
				i++
			}
			continue
		}
		b.WriteRune(r[i])
	}
	return b.String()
}
