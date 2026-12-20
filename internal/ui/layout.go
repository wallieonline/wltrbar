// Package ui provides the UI layout engine for the taskbar.
package ui

import (
	"image/color"
	"time"

	"github.com/developer/wltrbar/internal/render"
)

type Panel struct {
	Width      int
	Height     int
	Taskbar    *Taskbar
	Tray       *Tray
	Clock      *Clock
	LastUpdate time.Time
	Callbacks  PanelCallbacks
}

type Taskbar struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
	Tasks  []*TaskButton
}

type TaskButton struct {
	ID     string
	Title  string
	Icon   []byte // Icon data (premultiplied native ARGB32, IconW x IconH)
	IconW  int
	IconH  int
	X      float64
	Y      float64
	Width  float64
	Height float64
	State  TaskState
	Hover  bool
}

type TaskState int

const (
	TaskNormal TaskState = iota
	TaskActive
	TaskUrgent
)

type Tray struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
	Icons  []*TrayIcon
}

type TrayIcon struct {
	ID     string
	Icon   []byte // Icon data (premultiplied native ARGB32, IconW x IconH)
	IconW  int
	IconH  int
	X      float64
	Y      float64
	Width  float64
	Height float64
	Hover  bool
}

type Clock struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
	Time   string
	Date   string
}

type MouseEvent struct {
	X      float64
	Y      float64
	Button int // 1=left, 2=middle, 3=right
	Scroll int // -1=up, 1=down
	Type   EventType
}

type EventType int

const (
	EventMove EventType = iota
	EventClick
	EventScroll
)

type PanelCallbacks struct {
	OnTaskClick      func(task *TaskButton, button int)
	OnTaskRightClick func(task *TaskButton)
	OnTaskScroll     func(task *TaskButton, direction int)
	OnTrayClick      func(icon *TrayIcon, button int)
	OnTrayRightClick func(icon *TrayIcon)
}

func NewPanel(width, height int) *Panel {
	return &Panel{
		Width:  width,
		Height: height,
		Taskbar: &Taskbar{
			Height: float64(height - 2*PanelPaddingY),
		},
		Tray: &Tray{
			Height: float64(height - 2*PanelPaddingY),
		},
		Clock: &Clock{
			Width:  150,
			Height: float64(height - 2*PanelPaddingY),
		},
	}
}

func (p *Panel) CalculateLayout() {
	panelPaddingX := float64(PanelPaddingX)
	panelPaddingY := float64(PanelPaddingY)
	panelSpacing := float64(PanelSpacing)

	p.Taskbar.X = panelPaddingX
	p.Taskbar.Y = panelPaddingY

	p.Clock.X = float64(p.Width) - p.Clock.Width
	p.Clock.Y = panelPaddingY

	trayRightX := p.Clock.X - panelSpacing
	p.Tray.Y = panelPaddingY

	taskbarWidth := panelPaddingX
	for _, task := range p.Taskbar.Tasks {
		taskbarWidth += task.Width + float64(TaskbarSpacing)
	}
	if len(p.Taskbar.Tasks) > 0 {
		taskbarWidth -= float64(TaskbarSpacing)
	}
	p.Taskbar.Width = taskbarWidth

	trayWidth := float64(TrayPaddingX) * 2
	for _, icon := range p.Tray.Icons {
		trayWidth += icon.Width + float64(TraySpacing)
	}
	if len(p.Tray.Icons) > 0 {
		trayWidth -= float64(TraySpacing)
	}
	p.Tray.Width = trayWidth
	p.Tray.X = trayRightX - trayWidth

	if n := len(p.Taskbar.Tasks); n > 0 {
		avail := p.Tray.X - panelSpacing - p.Taskbar.X
		w := (avail - float64((n-1)*TaskbarSpacing)) / float64(n)
		if w > float64(TaskMaxWidth) {
			w = float64(TaskMaxWidth)
		}
		if w < 40 {
			w = 40
		}
		for _, task := range p.Taskbar.Tasks {
			task.Width = w
		}
	}

	taskX := p.Taskbar.X
	for _, task := range p.Taskbar.Tasks {
		task.X = taskX
		task.Y = p.Taskbar.Y
		taskX += task.Width + float64(TaskbarSpacing)
	}

	iconX := p.Tray.X + p.Tray.Width - float64(TrayPaddingX)
	for i := len(p.Tray.Icons) - 1; i >= 0; i-- {
		icon := p.Tray.Icons[i]
		icon.X = iconX - icon.Width
		icon.Y = p.Tray.Y + (p.Tray.Height-icon.Height)/2
		iconX = icon.X - float64(TraySpacing)
	}

	p.LastUpdate = time.Now()
}

func (p *Panel) AddTask(id, title string, icon []byte, state TaskState) {
	task := &TaskButton{
		ID:     id,
		Title:  title,
		Icon:   icon,
		Width:  float64(TaskMaxWidth),
		Height: 28,
		State:  state,
	}
	p.Taskbar.Tasks = append(p.Taskbar.Tasks, task)
	p.CalculateLayout()
}

func (p *Panel) RemoveTask(id string) {
	for i, task := range p.Taskbar.Tasks {
		if task.ID == id {
			p.Taskbar.Tasks = append(p.Taskbar.Tasks[:i], p.Taskbar.Tasks[i+1:]...)
			break
		}
	}
	p.CalculateLayout()
}

func (p *Panel) UpdateTask(id string, title string, state TaskState) {
	for _, task := range p.Taskbar.Tasks {
		if task.ID == id {
			task.Title = title
			task.State = state
			break
		}
	}
	p.CalculateLayout()
}

func (p *Panel) AddTrayIcon(id string, icon []byte) {
	trayIcon := &TrayIcon{
		ID:     id,
		Icon:   icon,
		Width:  float64(TrayIconSize),
		Height: float64(TrayIconSize),
	}
	p.Tray.Icons = append(p.Tray.Icons, trayIcon)
	p.CalculateLayout()
}

func (p *Panel) SetTrayIconPixmap(id string, data []byte, w, h int) {
	for _, icon := range p.Tray.Icons {
		if icon.ID == id {
			icon.Icon, icon.IconW, icon.IconH = data, w, h
		}
	}
}

func (p *Panel) RemoveTrayIcon(id string) {
	for i, icon := range p.Tray.Icons {
		if icon.ID == id {
			p.Tray.Icons = append(p.Tray.Icons[:i], p.Tray.Icons[i+1:]...)
			break
		}
	}
	p.CalculateLayout()
}

func (p *Panel) UpdateClock(now time.Time) {
	p.Clock.Time = now.Format("15:04")
	p.Clock.Date = now.Format("Monday 02 January")
	p.LastUpdate = now
}

func (p *Panel) FindTaskAtPosition(x, y float64) *TaskButton {
	for _, task := range p.Taskbar.Tasks {
		if x >= task.X && x < task.X+task.Width &&
			y >= task.Y && y < task.Y+task.Height {
			return task
		}
	}
	return nil
}

func (p *Panel) FindTrayIconAtPosition(x, y float64) *TrayIcon {
	for _, icon := range p.Tray.Icons {
		if x >= icon.X && x < icon.X+icon.Width &&
			y >= icon.Y && y < icon.Y+icon.Height {
			return icon
		}
	}
	return nil
}

func (p *Panel) Render(ctx *render.Context) {
	ctx.SetSourceRGBA(0xee/255.0, 0xee/255.0, 0xee/255.0, 1.0)
	ctx.Paint()

	ctx.SetSourceRGBA(0xbb/255.0, 0xbb/255.0, 0xbb/255.0, 1.0)
	ctx.SetLineWidth(1.0)
	ctx.Rectangle(0.5, 0.5, float64(p.Width)-1, float64(p.Height)-1)
	ctx.Stroke()

	p.renderTaskbar(ctx)

	p.renderTray(ctx)

	p.renderClock(ctx)
}

func (p *Panel) renderTaskbar(ctx *render.Context) {
	for _, task := range p.Taskbar.Tasks {
		var fillColor, borderColor color.Color
		switch task.State {
		case TaskActive:
			fillColor = TaskActiveBg()
			borderColor = TaskActiveBorder()
		case TaskUrgent:
			fillColor = TaskUrgentBg()
			borderColor = TaskUrgentBorder()
		default:
			if task.Hover {
				fillColor = TaskDefaultHover()
			} else {
				fillColor = TaskDefaultBg()
			}
			borderColor = TaskDefaultBorder()
		}

		render.DrawBox(ctx, task.X, task.Y, task.Width, task.Height,
			fillColor, borderColor, 1.0, 5.0)

		iconSize := 16.0
		iconY := task.Y + (task.Height-iconSize)/2

		textWidth, textHeight := render.MeasureText(ctx, task.Title, TaskFont, 0)
		totalWidth := iconSize + 4 + float64(textWidth)

		var iconX, textX float64
		maxTextWidth := int(task.Width - 4 - iconSize - 4 - 4)

		if totalWidth < task.Width-8 {
			iconX = task.X + (task.Width-totalWidth)/2
			textX = iconX + iconSize + 4
		} else {
			iconX = task.X + 4
			textX = iconX + iconSize + 4
		}

		if task.IconW > 0 {
			ctx.DrawARGB(task.Icon, task.IconW, task.IconH, iconX, iconY, iconSize, iconSize)
		} else {
			render.DrawIcon(ctx, iconX, iconY, iconSize, iconSize, nil)
		}

		textY := task.Y + (task.Height-float64(textHeight))/2
		render.DrawText(ctx, task.Title, textX, textY, TaskFont, TextColor(),
			maxTextWidth, render.EllipsizeEnd, render.AlignLeft)
	}
}

func (p *Panel) renderTray(ctx *render.Context) {
	if len(p.Tray.Icons) == 0 {
		return
	}

	render.DrawBox(ctx, p.Tray.X, p.Tray.Y, p.Tray.Width, p.Tray.Height,
		TrayBg(), nil, 0, 3.0)

	for _, icon := range p.Tray.Icons {
		if icon.IconW > 0 {
			ctx.DrawARGB(icon.Icon, icon.IconW, icon.IconH, icon.X, icon.Y, icon.Width, icon.Height)
		} else {
			render.DrawIcon(ctx, icon.X, icon.Y, icon.Width, icon.Height, nil)
		}
	}
}

func (p *Panel) renderClock(ctx *render.Context) {
	timeY := p.Clock.Y + 2
	render.DrawText(ctx, p.Clock.Time, p.Clock.X+1, timeY, ClockTimeFont, TextColor(),
		int(p.Clock.Width-2), render.EllipsizeNone, render.AlignCenter)

	dateY := timeY + 12
	render.DrawText(ctx, p.Clock.Date, p.Clock.X+1, dateY, ClockDateFont, TextColor(),
		int(p.Clock.Width-2), render.EllipsizeNone, render.AlignCenter)
}

func (p *Panel) HandleMouseMove(x, y float64) {
	for _, task := range p.Taskbar.Tasks {
		task.Hover = false
		if x >= task.X && x < task.X+task.Width &&
			y >= task.Y && y < task.Y+task.Height {
			task.Hover = true
		}
	}

	for _, icon := range p.Tray.Icons {
		icon.Hover = false
		if x >= icon.X && x < icon.X+icon.Width &&
			y >= icon.Y && y < icon.Y+icon.Height {
			icon.Hover = true
		}
	}
}

func (p *Panel) HandleMouseClick(x, y float64, button int) {
	if task := p.FindTaskAtPosition(x, y); task != nil {
		if button == 3 && p.Callbacks.OnTaskRightClick != nil {
			p.Callbacks.OnTaskRightClick(task)
		} else if p.Callbacks.OnTaskClick != nil {
			p.Callbacks.OnTaskClick(task, button)
		}
		return
	}

	if icon := p.FindTrayIconAtPosition(x, y); icon != nil {
		if button == 3 && p.Callbacks.OnTrayRightClick != nil {
			p.Callbacks.OnTrayRightClick(icon)
		} else if p.Callbacks.OnTrayClick != nil {
			p.Callbacks.OnTrayClick(icon, button)
		}
		return
	}
}

func (p *Panel) HandleMouseScroll(x, y float64, direction int) {
	if task := p.FindTaskAtPosition(x, y); task != nil {
		if p.Callbacks.OnTaskScroll != nil {
			p.Callbacks.OnTaskScroll(task, direction)
		}
		return
	}
}
