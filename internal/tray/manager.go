package tray

import (
	"fmt"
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
	go m.handleSignals()
	return m, nil
}

func (m *Manager) handleSignals() {
	ch := make(chan *dbus.Signal, 16)
	m.conn.Signal(ch)
	for sig := range ch {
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
		data, w, h := ARGBNative(item.IconPixmap, 22)
		if data == nil {
			if ic := icons.ByName(item.IconName, 22); ic != nil {
				data, w, h = ic.Data, ic.W, ic.H
			}
		}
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

// HandleClick activates an item (AppIndicators get their context menu instead).
func (m *Manager) HandleClick(id string, x, y int32) error {
	it, err := m.item(id)
	if err != nil {
		return err
	}
	if it.IsAppIndicator() {
		return it.ContextMenu(m.conn, x, y)
	}
	return it.Activate(m.conn, x, y)
}

func (m *Manager) HandleRightClick(id string, x, y int32) error {
	it, err := m.item(id)
	if err != nil {
		return err
	}
	return it.ContextMenu(m.conn, x, y)
}

func (m *Manager) Close() { m.watcher.Close() }
