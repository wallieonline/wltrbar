package main

import (
	"fmt"
	"os"
	"os/signal"
	"strconv"
	gosync "sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/developer/wltrbar/internal/icons"
	"github.com/developer/wltrbar/internal/render"
	"github.com/developer/wltrbar/internal/tray"
	"github.com/developer/wltrbar/internal/ui"
	"github.com/developer/wltrbar/wayland"
	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

const (
	stateMinimized = 1 << 1
	stateActivated = 1 << 2
	btnLeft        = 0x110
	btnRight       = 0x111
)

type topInfo struct {
	title, appID string
	icon         *icons.Icon
	state        uint32
	ready        bool
}

func main() {
	wfd, _ := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	var quit atomic.Bool
	stop := func() { quit.Store(true); unix.Write(wfd, []byte{1, 0, 0, 0, 0, 0, 0, 0}) }

	var qmu gosync.Mutex
	var queue []func()
	post := func(f func()) {
		qmu.Lock()
		queue = append(queue, f)
		qmu.Unlock()
		unix.Write(wfd, []byte{1, 0, 0, 0, 0, 0, 0, 0})
	}
	drain := func() {
		var buf [8]byte
		unix.Read(wfd, buf[:])
		qmu.Lock()
		q := queue
		queue = nil
		qmu.Unlock()
		for _, f := range q {
			f()
		}
	}

	panel := ui.NewPanel(1920, ui.PanelHeight)
	tops := map[uint32]*topInfo{}
	var order []uint32
	dirty := true
	lastMinute := -1

	sync := func() {
		panel.Taskbar.Tasks = panel.Taskbar.Tasks[:0]
		for _, id := range order {
			t := tops[id]
			if !t.ready {
				continue
			}
			st := ui.TaskNormal
			if t.state&stateActivated != 0 {
				st = ui.TaskActive
			}
			title := t.title
			if title == "" {
				title = t.appID
			}
			panel.AddTask(strconv.Itoa(int(id)), title, nil, st)
			if t.icon != nil {
				tk := panel.Taskbar.Tasks[len(panel.Taskbar.Tasks)-1]
				tk.Icon, tk.IconW, tk.IconH = t.icon.Data, t.icon.W, t.icon.H
			}
		}
		panel.CalculateLayout()
		dirty = true
	}

	redraw := func() {
		pix, w, h, stride := wayland.Buffer()
		if pix == nil {
			return
		}
		if w != panel.Width {
			panel.Width, panel.Height = w, h
			panel.CalculateLayout()
		}
		surf, err := render.NewImageSurface(pix, w, h)
		if err != nil || stride != w*4 {
			return
		}
		ctx := surf.NewContext()
		panel.Render(ctx)
		ctx.Destroy()
		surf.Flush()
		surf.Destroy()
		wayland.Commit()
		dirty = false
	}

	topOf := func(t *ui.TaskButton) (uint32, *topInfo) {
		id, err := strconv.Atoi(t.ID)
		if err != nil {
			return 0, nil
		}
		return uint32(id), tops[uint32(id)]
	}
	panel.Callbacks.OnTaskClick = func(t *ui.TaskButton, button int) {
		id, ti := topOf(t)
		if ti == nil {
			return
		}
		switch button {
		case 1:
			if ti.state&stateActivated != 0 && ti.state&stateMinimized == 0 {
				wayland.Minimize(id)
			} else {
				wayland.Unminimize(id)
				wayland.Activate(id)
			}
		}
	}
	var menu *ui.Menu
	menuDirty := false
	menuPressed := -1
	closeMenu := func() {
		wayland.MenuClose()
		menu = nil
	}
	drawMenu := func() {
		pix, w, h, _ := wayland.MenuBuffer()
		if pix == nil || menu == nil {
			return
		}
		surf, err := render.NewImageSurface(pix, w, h)
		if err != nil {
			return
		}
		ctx := surf.NewContext()
		ctx.Save()
		ctx.SetSourceRGBA(0, 0, 0, 0)
		ctx.Paint()
		ctx.Restore()
		menu.Render(ctx)
		ctx.Destroy()
		surf.Flush()
		surf.Destroy()
		wayland.MenuCommit()
		menuDirty = false
	}
	panel.Callbacks.OnTaskRightClick = func(t *ui.TaskButton) {
		id, ti := topOf(t)
		if ti == nil {
			return
		}
		toggle := ui.MenuItem{Label: "Minimaliseren", Action: func() { wayland.Minimize(id) }}
		if ti.state&stateMinimized != 0 {
			toggle = ui.MenuItem{Label: "Herstellen", Action: func() { wayland.Unminimize(id); wayland.Activate(id) }}
		}
		menu = ui.NewMenu(toggle, ui.MenuItem{Label: "Sluiten", Action: func() { wayland.Close(id) }})
		w, h := menu.Size()
		if err := wayland.MenuOpen(int(t.X), w, h); err != nil {
			fmt.Fprintln(os.Stderr, err)
			menu = nil
		}
	}
	panel.Callbacks.OnTaskScroll = func(t *ui.TaskButton, dir int) {
		tasks := panel.Taskbar.Tasks
		for i, tk := range tasks {
			if tk == t {
				n := tasks[(i+dir+len(tasks))%len(tasks)]
				if id, ti := topOf(n); ti != nil {
					wayland.Unminimize(id)
					wayland.Activate(id)
				}
				return
			}
		}
	}
	panel.UpdateClock(time.Now())

	wayland.SetHandler(wayland.Handler{
		Configure: func(w, h int) {
			panel.Width, panel.Height = w, h
			panel.Taskbar.Height = float64(h - 2*ui.PanelPaddingY)
			panel.CalculateLayout()
			redraw()
		},
		Closed:        stop,
		MenuConfigure: func() { menuDirty = true },
		MenuClosed:    func() { menu = nil },
		MenuPointer: func(ev wayland.PointerEvent, x, y int, b uint32) {
			if menu == nil {
				return
			}
			switch ev {
			case wayland.PtrEnter, wayland.PtrMotion:
				if i := menu.ItemAt(y); i != menu.Hover {
					menu.Hover = i
					menuDirty = true
				}
			case wayland.PtrLeave:
				menu.Hover = -1
				menuDirty = true
			case wayland.PtrPress:
				menuPressed = -1
				if b == btnLeft {
					menuPressed = menu.ItemAt(y)
				}
			case wayland.PtrRelease:
				if i := menu.ItemAt(y); i >= 0 && i == menuPressed && b == btnLeft {
					act := menu.Items[i].Action
					menuPressed = -1
					closeMenu()
					if act != nil {
						act()
					}
				}
			}
		},
		Toplevel: func(id uint32, ev wayland.ToplevelEvent, s string, st uint32) {
			t := tops[id]
			switch ev {
			case wayland.TopNew:
				tops[id] = &topInfo{}
				order = append(order, id)
				return
			case wayland.TopTitle:
				t.title = s
			case wayland.TopAppID:
				t.appID = s
				go func() {
					ic := icons.ForApp(s, 16)
					post(func() {
						if tops[id] != nil && ic != nil {
							tops[id].icon = ic
							sync()
						}
					})
				}()
			case wayland.TopState:
				t.state = st
			case wayland.TopDone:
				t.ready = true
				sync()
			case wayland.TopClosed:
				delete(tops, id)
				for i, o := range order {
					if o == id {
						order = append(order[:i], order[i+1:]...)
						break
					}
				}
				sync()
			}
		},
		Pointer: func(ev wayland.PointerEvent, x, y int, b uint32) {
			switch ev {
			case wayland.PtrMotion, wayland.PtrEnter:
				panel.HandleMouseMove(float64(x), float64(y))
				dirty = true
			case wayland.PtrLeave:
				panel.HandleMouseMove(-1, -1)
				dirty = true
			case wayland.PtrScroll:
				dir := 1
				if b == 2 {
					dir = -1
				}
				panel.HandleMouseScroll(float64(x), float64(y), dir)
			case wayland.PtrPress:
				if menu != nil {
					closeMenu()
					return
				}
				btn := map[uint32]int{btnLeft: 1, btnRight: 3}[b]
				if btn != 0 {
					panel.HandleMouseClick(float64(x), float64(y), btn)
				}
			}
		},
	})

	var trayMgr *tray.Manager
	if conn, err := dbus.ConnectSessionBus(); err != nil {
		fmt.Fprintln(os.Stderr, "tray disabled:", err)
	} else if trayMgr, err = tray.NewManager(conn, post); err != nil {
		fmt.Fprintln(os.Stderr, "tray disabled:", err)
		trayMgr = nil
	} else {
		defer trayMgr.Close()
		trayMgr.OnAdd = func(id string) { panel.AddTrayIcon(id, nil); dirty = true }
		trayMgr.OnRemove = func(id string) { panel.RemoveTrayIcon(id); dirty = true }
		trayMgr.OnIcon = func(id string, d []byte, w, h int) { panel.SetTrayIconPixmap(id, d, w, h); dirty = true }
		var openTrayMenu func(id string, node *tray.MenuNode, x int, back func())
		openTrayMenu = func(id string, node *tray.MenuNode, x int, back func()) {
			var items []ui.MenuItem
			if back != nil {
				items = append(items, ui.MenuItem{Label: "‹ Terug", Action: back}, ui.MenuItem{Separator: true})
			}
			for _, c := range node.Children {
				c := c
				it := ui.MenuItem{Label: c.Label, Separator: c.Separator, Disabled: !c.Enabled}
				switch c.Toggle {
				case "checkmark":
					it.Check = 1
				case "radio":
					it.Check = 2
				}
				it.Checked = c.ToggleState == 1
				if c.HasChildren {
					it.Submenu = true
					it.Action = func() { openTrayMenu(id, c, x, func() { openTrayMenu(id, node, x, back) }) }
				} else {
					it.Action = func() {
						go func() {
							if err := trayMgr.MenuClick(id, c.ID); err != nil {
								fmt.Fprintln(os.Stderr, "tray menu click:", err)
							}
						}()
					}
				}
				items = append(items, it)
			}
			if len(items) == 0 {
				return
			}
			menu = ui.NewMenu(items...)
			menu.Fit()
			w, h := menu.Size()
			if err := wayland.MenuOpen(x, w, h); err != nil {
				fmt.Fprintln(os.Stderr, err)
				menu = nil
			}
		}
		showTrayMenu := func(i *ui.TrayIcon) {
			id, x := i.ID, int(i.X)
			node, err := trayMgr.Menu(id)
			if err != nil {
				fmt.Fprintln(os.Stderr, "tray menu:", err)
				return
			}
			post(func() { openTrayMenu(id, node, x, nil) })
		}
		panel.Callbacks.OnTrayClick = func(i *ui.TrayIcon, b int) {
			x, y := int32(i.X+i.Width/2), int32(0)
			go func() {
				menu, err := trayMgr.HandleClick(i.ID, x, y)
				if err != nil {
					fmt.Fprintln(os.Stderr, "tray click:", err)
				}
				if menu {
					showTrayMenu(i)
				}
			}()
		}
		panel.Callbacks.OnTrayRightClick = func(i *ui.TrayIcon) {
			x, y := int32(i.X+i.Width/2), int32(0)
			go func() {
				menu, err := trayMgr.HandleRightClick(i.ID, x, y)
				if err != nil {
					fmt.Fprintln(os.Stderr, "tray menu:", err)
				}
				if menu {
					showTrayMenu(i)
				}
			}()
		}
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; stop() }()

	if err := wayland.Connect(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer wayland.Disconnect()
	if err := wayland.Create(ui.PanelHeight); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	err := wayland.Run(wfd, 1000, func() bool {
		drain()
		if now := time.Now(); now.Minute() != lastMinute {
			lastMinute = now.Minute()
			panel.UpdateClock(now)
			dirty = true
		}
		if dirty {
			redraw()
		}
		if menuDirty {
			drawMenu()
		}
		return !quit.Load()
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
