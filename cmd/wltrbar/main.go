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
	outputs      map[int]bool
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

	panels := map[int]*ui.Panel{}
	tops := map[uint32]*topInfo{}
	var order []uint32
	dirty := map[int]bool{}
	lastMinute := -1
	numOutputs := 1
	curOutput := 0

	markAll := func() {
		for i := range panels {
			dirty[i] = true
		}
	}

	syncPanel := func(outputID int) {
		p := panels[outputID]
		if p == nil {
			return
		}
		p.Taskbar.Tasks = p.Taskbar.Tasks[:0]
		for _, id := range order {
			t := tops[id]
			if !t.ready {
				continue
			}
			if numOutputs > 1 && len(t.outputs) > 0 && !t.outputs[outputID] {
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
			p.AddTask(strconv.Itoa(int(id)), title, nil, st)
			if t.icon != nil {
				tk := p.Taskbar.Tasks[len(p.Taskbar.Tasks)-1]
				tk.Icon, tk.IconW, tk.IconH = t.icon.Data, t.icon.W, t.icon.H
			}
		}
		p.CalculateLayout()
		dirty[outputID] = true
	}
	sync := func() {
		for i := range panels {
			syncPanel(i)
		}
	}

	redrawOutput := func(i int) {
		p := panels[i]
		if p == nil {
			return
		}
		dirty[i] = false
		pix, w, h, stride := wayland.Buffer(i)
		if pix == nil {
			return
		}
		if w != p.Width || h != p.Height {
			p.Width, p.Height = w, h
			p.Taskbar.Height = float64(h - 2*ui.PanelPaddingY)
			p.CalculateLayout()
		}
		surf, err := render.NewImageSurface(pix, w, h)
		if err != nil || stride != w*4 {
			return
		}
		ctx := surf.NewContext()
		p.Render(ctx)
		ctx.Destroy()
		surf.Flush()
		surf.Destroy()
		wayland.Commit(i)
	}

	topOf := func(t *ui.TaskButton) (uint32, *topInfo) {
		id, err := strconv.Atoi(t.ID)
		if err != nil {
			return 0, nil
		}
		return uint32(id), tops[uint32(id)]
	}
	onTaskClick := func(t *ui.TaskButton, button int) {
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
	onTaskRightClick := func(t *ui.TaskButton) {
		id, ti := topOf(t)
		if ti == nil {
			return
		}
		toggle := ui.MenuItem{Label: "Minimize", Action: func() { wayland.Minimize(id) }}
		if ti.state&stateMinimized != 0 {
			toggle = ui.MenuItem{Label: "Restore", Action: func() { wayland.Unminimize(id); wayland.Activate(id) }}
		}
		menu = ui.NewMenu(toggle, ui.MenuItem{Label: "Close", Action: func() { wayland.Close(id) }})
		w, h := menu.Size()
		if err := wayland.MenuOpen(curOutput, int(t.X), w, h); err != nil {
			fmt.Fprintln(os.Stderr, err)
			menu = nil
		}
	}
	onTaskScroll := func(t *ui.TaskButton, dir int) {
		p := panels[curOutput]
		if p == nil {
			return
		}
		tasks := p.Taskbar.Tasks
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
	var trayClick func(*ui.TrayIcon, int)
	var trayRightClick func(*ui.TrayIcon)
	newPanel := func(w, h int) *ui.Panel {
		p := ui.NewPanel(w, h)
		p.Taskbar.Height = float64(h - 2*ui.PanelPaddingY)
		p.Callbacks.OnTaskClick = onTaskClick
		p.Callbacks.OnTaskRightClick = onTaskRightClick
		p.Callbacks.OnTaskScroll = onTaskScroll
		p.Callbacks.OnTrayClick = func(i *ui.TrayIcon, b int) {
			if trayClick != nil {
				trayClick(i, b)
			}
		}
		p.Callbacks.OnTrayRightClick = func(i *ui.TrayIcon) {
			if trayRightClick != nil {
				trayRightClick(i)
			}
		}
		p.UpdateClock(time.Now())
		return p
	}

	wayland.SetHandler(wayland.Handler{
		Configure: func(outputID, w, h int) {
			if n := wayland.NumOutputs(); n > numOutputs {
				numOutputs = n
			}
			p := panels[outputID]
			if p == nil {
				p = newPanel(w, h)
				panels[outputID] = p
			}
			p.Width, p.Height = w, h
			p.Taskbar.Height = float64(h - 2*ui.PanelPaddingY)
			syncPanel(outputID)
			redrawOutput(outputID)
		},
		Fatal: func() {
			fmt.Fprintln(os.Stderr, "required Wayland global removed, exiting")
			stop()
		},
		Closed: func(outputID int) {
			delete(panels, outputID)
			delete(dirty, outputID)
			for _, t := range tops {
				delete(t.outputs, outputID)
			}
		},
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
				tops[id] = &topInfo{outputs: map[int]bool{}}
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
		ToplevelOutput: func(id uint32, outputID int, enter bool) {
			if t := tops[id]; t != nil {
				if enter {
					t.outputs[outputID] = true
				} else {
					delete(t.outputs, outputID)
				}
				syncPanel(outputID)
			}
		},
		Pointer: func(outputID int, ev wayland.PointerEvent, x, y int, b uint32) {
			curOutput = outputID
			panel := panels[outputID]
			if panel == nil {
				return
			}
			switch ev {
			case wayland.PtrMotion, wayland.PtrEnter:
				panel.HandleMouseMove(float64(x), float64(y))
				dirty[outputID] = true
			case wayland.PtrLeave:
				panel.HandleMouseMove(-1, -1)
				dirty[outputID] = true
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
		trayMgr.OnAdd = func(id string) {
			for _, p := range panels {
				p.AddTrayIcon(id, nil)
			}
			markAll()
		}
		trayMgr.OnRemove = func(id string) {
			for _, p := range panels {
				p.RemoveTrayIcon(id)
			}
			markAll()
		}
		trayMgr.OnIcon = func(id string, d []byte, w, h int) {
			for _, p := range panels {
				p.SetTrayIconPixmap(id, d, w, h)
			}
			markAll()
		}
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
			if err := wayland.MenuOpen(curOutput, x, w, h); err != nil {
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
		trayClick = func(i *ui.TrayIcon, b int) {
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
		trayRightClick = func(i *ui.TrayIcon) {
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
	if numOutputs = wayland.NumOutputs(); numOutputs == 0 {
		numOutputs = 1
	}
	if err := wayland.Create(ui.PanelHeight); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	err := wayland.Run(wfd, 1000, func() bool {
		drain()
		if now := time.Now(); now.Minute() != lastMinute {
			lastMinute = now.Minute()
			for _, p := range panels {
				p.UpdateClock(now)
			}
			markAll()
		}
		for i, d := range dirty {
			if d {
				redrawOutput(i)
			}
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
