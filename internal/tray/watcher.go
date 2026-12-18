// Package tray implements the StatusNotifierItem (SNI) system tray via D-Bus.
package tray

import (
	"fmt"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	WatcherPath     = "/StatusNotifierWatcher"
	KdeWatcher      = "org.kde.StatusNotifierWatcher"
	FreeWatcher     = "org.freedesktop.StatusNotifierWatcher"
	DefaultItemPath = "/StatusNotifierItem"
)

// ErrWatcherExists means another program already is the watcher
var ErrWatcherExists = fmt.Errorf("tray: a StatusNotifierWatcher is already running")

// Watcher keeps the list of registered items
type Watcher struct {
	conn       *dbus.Conn
	props      *prop.Properties
	mu         sync.Mutex
	items      []string        // bus name + object path, e.g. :1.42/StatusNotifierItem
	hosts      map[string]bool // unique bus names of the hosts
	OnRegister func(service string)
	OnRemove   func(service string)
}

// NewWatcher claims both watcher names; ErrWatcherExists when one is taken
func NewWatcher(conn *dbus.Conn) (w *Watcher, err error) {
	var reply dbus.RequestNameReply
	var spec prop.Map
	var node *introspect.Node
	w = &Watcher{conn: conn, hosts: make(map[string]bool)}

	// Export watcher object for both interfaces
	for _, iface := range []string{KdeWatcher, FreeWatcher} {
		err = conn.Export(w, WatcherPath, iface)
		if err != nil {
			return nil, fmt.Errorf("failed to export watcher: %w", err)
		}
	}

	// Set up properties
	spec = prop.Map{}
	for _, iface := range []string{KdeWatcher, FreeWatcher} {
		spec[iface] = map[string]*prop.Prop{
			"RegisteredStatusNotifierItems":  {Value: []string{}, Emit: prop.EmitTrue},
			"IsStatusNotifierHostRegistered": {Value: false, Emit: prop.EmitTrue},
			"ProtocolVersion":                {Value: int32(0), Emit: prop.EmitConst},
		}
	}
	w.props, err = prop.Export(conn, WatcherPath, spec)
	if err != nil {
		return nil, fmt.Errorf("failed to export properties: %w", err)
	}

	// Set up introspection
	node = &introspect.Node{
		Name: WatcherPath,
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			watcherInterface(KdeWatcher),
			watcherInterface(FreeWatcher),
		},
	}
	err = conn.Export(introspect.NewIntrospectable(node), WatcherPath, "org.freedesktop.DBus.Introspectable")
	if err != nil {
		return nil, fmt.Errorf("failed to export introspectable: %w", err)
	}

	// Request names (KDE first, as that's what clients look for)
	for _, name := range []string{KdeWatcher, FreeWatcher} {
		reply, err = conn.RequestName(name, dbus.NameFlagDoNotQueue)
		if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
			w.Close()
			if err == nil {
				err = ErrWatcherExists
			}
			return nil, fmt.Errorf("failed to request name %s: %w", name, err)
		}
	}

	return
}

// Close gives up both names and unexports the object
func (w *Watcher) Close() {
	for _, name := range []string{KdeWatcher, FreeWatcher} {
		w.conn.ReleaseName(name)
		w.conn.Export(nil, WatcherPath, name)
	}
	w.conn.Export(nil, WatcherPath, "org.freedesktop.DBus.Properties")
	w.conn.Export(nil, WatcherPath, "org.freedesktop.DBus.Introspectable")
}

// Items returns the registered items
func (w *Watcher) Items() (items []string) {
	w.mu.Lock()
	items = append(items, w.items...)
	w.mu.Unlock()
	return
}

// RegisterStatusNotifierItem accepts a bus name or an object path
func (w *Watcher) RegisterStatusNotifierItem(sender dbus.Sender, service string) *dbus.Error {
	var item string
	switch {
	case strings.HasPrefix(service, "/"):
		item = string(sender) + service
	case service == "":
		return dbus.MakeFailedError(fmt.Errorf("empty service"))
	default:
		item = service + DefaultItemPath
	}
	w.add(item)
	return nil
}

// RegisterStatusNotifierHost registers a host
func (w *Watcher) RegisterStatusNotifierHost(sender dbus.Sender, service string) *dbus.Error {
	var first bool
	w.mu.Lock()
	first = len(w.hosts) == 0
	w.hosts[string(sender)] = true
	w.mu.Unlock()
	if first {
		w.setProp("IsStatusNotifierHostRegistered", true)
	}
	w.emit("StatusNotifierHostRegistered")
	return nil
}

func (w *Watcher) add(item string) {
	w.mu.Lock()
	for _, existing := range w.items {
		if existing == item {
			w.mu.Unlock()
			return
		}
	}
	w.items = append(w.items, item)
	w.mu.Unlock()
	w.setProp("RegisteredStatusNotifierItems", w.Items())
	w.emit("StatusNotifierItemRegistered", item)
	if w.OnRegister != nil {
		w.OnRegister(item)
	}
}

// NameLost drops the items and hosts of a bus name that left the bus
func (w *Watcher) NameLost(name string) {
	var kept []string
	var removed []string
	var hostsLeft bool
	var hostGone bool
	w.mu.Lock()
	for _, item := range w.items {
		if ItemBus(item) == name {
			removed = append(removed, item)
		} else {
			kept = append(kept, item)
		}
	}
	w.items = kept
	hostGone = w.hosts[name]
	delete(w.hosts, name)
	hostsLeft = len(w.hosts) > 0
	w.mu.Unlock()
	if len(removed) > 0 {
		w.setProp("RegisteredStatusNotifierItems", w.Items())
	}
	for _, item := range removed {
		w.emit("StatusNotifierItemUnregistered", item)
		if w.OnRemove != nil {
			w.OnRemove(item)
		}
	}
	if hostGone {
		w.emit("StatusNotifierHostUnregistered")
		if !hostsLeft {
			w.setProp("IsStatusNotifierHostRegistered", false)
		}
	}
}

func (w *Watcher) setProp(name string, value any) {
	for _, iface := range []string{KdeWatcher, FreeWatcher} {
		w.props.SetMust(iface, name, value)
	}
}

func (w *Watcher) emit(member string, args ...any) {
	for _, iface := range []string{KdeWatcher, FreeWatcher} {
		w.conn.Emit(WatcherPath, iface+"."+member, args...)
	}
}

// ItemBus returns the bus name of a registered item string
func ItemBus(item string) string {
	i := strings.Index(item, "/")
	if i < 0 {
		return item
	}
	return item[:i]
}

// ItemPath returns the object path of a registered item string
func ItemPath(item string) dbus.ObjectPath {
	i := strings.Index(item, "/")
	if i < 0 {
		return DefaultItemPath
	}
	return dbus.ObjectPath(item[i:])
}

// watcherInterface describes the watcher interface for introspection
func watcherInterface(name string) introspect.Interface {
	service := []introspect.Arg{{Name: "service", Type: "s", Direction: "in"}}
	return introspect.Interface{
		Name: name,
		Methods: []introspect.Method{
			{Name: "RegisterStatusNotifierItem", Args: service},
			{Name: "RegisterStatusNotifierHost", Args: service},
		},
		Properties: []introspect.Property{
			{Name: "RegisteredStatusNotifierItems", Type: "as", Access: "read"},
			{Name: "IsStatusNotifierHostRegistered", Type: "b", Access: "read"},
			{Name: "ProtocolVersion", Type: "i", Access: "read"},
		},
		Signals: []introspect.Signal{
			{Name: "StatusNotifierItemRegistered", Args: []introspect.Arg{{Type: "s"}}},
			{Name: "StatusNotifierItemUnregistered", Args: []introspect.Arg{{Type: "s"}}},
			{Name: "StatusNotifierHostRegistered"},
			{Name: "StatusNotifierHostUnregistered"},
		},
	}
}
