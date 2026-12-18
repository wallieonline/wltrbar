// Package ui provides the UI layout engine for the taskbar.
package ui

import (
	"image/color"
	"time"

	"github.com/developer/wltrbar/internal/render"
)

// Panel represents the main taskbar panel
type Panel struct {
	Width      int
	Height     int
	Taskbar    *Taskbar
	Tray       *Tray
	Clock      *Clock
	LastUpdate time.Time
	Callbacks  PanelCallbacks
}

// Taskbar represents the taskbar area with window buttons
type Taskbar struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
	Tasks  []*TaskButton
}

// TaskButton represents a single window button
type TaskButton struct {
	ID       string
	Title    string
	Icon     []byte // Icon data (premultiplied native ARGB32, IconW x IconH)
	IconW    int
	IconH    int
	X        float64
	Y        float64
	Width    float64
	Height   float64
	State    TaskState
	Hover    bool
}

// TaskState represents the state of a task button
type TaskState int

const (
	TaskNormal TaskState = iota
	TaskActive
	TaskUrgent
)

// Tray represents the system tray area
type Tray struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
	Icons  []*TrayIcon
}

// TrayIcon represents a single tray icon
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

// Clock represents the clock area
type Clock struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
	Time   string
	Date   string
}

// MouseEvent represents a mouse event
type MouseEvent struct {
	X      float64
	Y      float64
	Button int    // 1=left, 2=middle, 3=right
	Scroll int    // -1=up, 1=down
	Type   EventType
}

// EventType represents the type of mouse event
type EventType int

const (
	EventMove EventType = iota
	EventClick
	EventScroll
)

// PanelCallbacks contains callbacks for panel events
type PanelCallbacks struct {
	OnTaskClick      func(task *TaskButton, button int)
	OnTaskRightClick func(task *TaskButton)
	OnTaskScroll     func(task *TaskButton, direction int)
	OnTrayClick      func(icon *TrayIcon, button int)
	OnTrayRightClick func(icon *TrayIcon)
}

// NewPanel creates a new panel with the given dimensions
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
			Width:  150, // From test
			Height: float64(height - 2*PanelPaddingY),
		},
	}
}

// CalculateLayout calculates the layout of all components
func (p *Panel) CalculateLayout() {
	// Panel: padding 4px horizontal, 2px vertical
	panelPaddingX := float64(PanelPaddingX)
	panelPaddingY := float64(PanelPaddingY)
	panelSpacing := float64(PanelSpacing)

	// Taskbar starts at left padding
	p.Taskbar.X = panelPaddingX
	p.Taskbar.Y = panelPaddingY

	// Clock is at the right edge
	p.Clock.X = float64(p.Width) - p.Clock.Width
	p.Clock.Y = panelPaddingY

	// Tray is between taskbar and clock, right-aligned against clock
	trayRightX := p.Clock.X - panelSpacing
	p.Tray.Y = panelPaddingY

	// Calculate taskbar width based on tasks
	taskbarWidth := panelPaddingX
	for _, task := range p.Taskbar.Tasks {
		taskbarWidth += task.Width + float64(TaskbarSpacing)
	}
	// Remove last spacing
	if len(p.Taskbar.Tasks) > 0 {
		taskbarWidth -= float64(TaskbarSpacing)
	}
	p.Taskbar.Width = taskbarWidth

	// Calculate tray width based on icons (right-aligned, grows left)
	trayWidth := float64(TrayPaddingX) * 2
	for _, icon := range p.Tray.Icons {
		trayWidth += icon.Width + float64(TraySpacing)
	}
	if len(p.Tray.Icons) > 0 {
		trayWidth -= float64(TraySpacing)
	}
	p.Tray.Width = trayWidth
	p.Tray.X = trayRightX - trayWidth

	// Shrink task buttons to fit the available space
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

	// Position task buttons
	taskX := p.Taskbar.X
	for _, task := range p.Taskbar.Tasks {
		task.X = taskX
		task.Y = p.Taskbar.Y
		taskX += task.Width + float64(TaskbarSpacing)
	}

	// Position tray icons (right to left)
	iconX := p.Tray.X + p.Tray.Width - float64(TrayPaddingX)
	for i := len(p.Tray.Icons) - 1; i >= 0; i-- {
		icon := p.Tray.Icons[i]
		icon.X = iconX - icon.Width
		icon.Y = p.Tray.Y + (p.Tray.Height-icon.Height)/2
		iconX = icon.X - float64(TraySpacing)
	}

	p.LastUpdate = time.Now()
}

// AddTask adds a new task button to the taskbar
func (p *Panel) AddTask(id, title string, icon []byte, state TaskState) {
	task := &TaskButton{
		ID:     id,
		Title:  title,
		Icon:   icon,
		Width:  float64(TaskMaxWidth),
		Height: 28, // From test
		State:  state,
	}
	p.Taskbar.Tasks = append(p.Taskbar.Tasks, task)
	p.CalculateLayout()
}

// RemoveTask removes a task button from the taskbar
func (p *Panel) RemoveTask(id string) {
	for i, task := range p.Taskbar.Tasks {
		if task.ID == id {
			p.Taskbar.Tasks = append(p.Taskbar.Tasks[:i], p.Taskbar.Tasks[i+1:]...)
			break
		}
	}
	p.CalculateLayout()
}

// UpdateTask updates a task button's title and state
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

// AddTrayIcon adds a new icon to the tray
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

// SetTrayIconPixmap sets the pixels of a tray icon
func (p *Panel) SetTrayIconPixmap(id string, data []byte, w, h int) {
	for _, icon := range p.Tray.Icons {
		if icon.ID == id {
			icon.Icon, icon.IconW, icon.IconH = data, w, h
		}
	}
}

// RemoveTrayIcon removes an icon from the tray
func (p *Panel) RemoveTrayIcon(id string) {
	for i, icon := range p.Tray.Icons {
		if icon.ID == id {
			p.Tray.Icons = append(p.Tray.Icons[:i], p.Tray.Icons[i+1:]...)
			break
		}
	}
	p.CalculateLayout()
}

// UpdateClock updates the clock time and date
func (p *Panel) UpdateClock(now time.Time) {
	p.Clock.Time = now.Format("15:04")
	p.Clock.Date = now.Format("Monday 02 January")
	p.LastUpdate = now
}

// FindTaskAtPosition finds the task button at the given position
func (p *Panel) FindTaskAtPosition(x, y float64) *TaskButton {
	for _, task := range p.Taskbar.Tasks {
		if x >= task.X && x < task.X+task.Width &&
			y >= task.Y && y < task.Y+task.Height {
			return task
		}
	}
	return nil
}

// FindTrayIconAtPosition finds the tray icon at the given position
func (p *Panel) FindTrayIconAtPosition(x, y float64) *TrayIcon {
	for _, icon := range p.Tray.Icons {
		if x >= icon.X && x < icon.X+icon.Width &&
			y >= icon.Y && y < icon.Y+icon.Height {
			return icon
		}
	}
	return nil
}

// Render renders the panel to the given surface
func (p *Panel) Render(ctx *render.Context) {
	// Draw panel background
	ctx.SetSourceRGBA(0xee/255.0, 0xee/255.0, 0xee/255.0, 1.0)
	ctx.Paint()

	// Draw panel border
	ctx.SetSourceRGBA(0xbb/255.0, 0xbb/255.0, 0xbb/255.0, 1.0)
	ctx.SetLineWidth(1.0)
	ctx.Rectangle(0.5, 0.5, float64(p.Width)-1, float64(p.Height)-1)
	ctx.Stroke()

	// Render taskbar
	p.renderTaskbar(ctx)

	// Render tray
	p.renderTray(ctx)

	// Render clock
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

		// Draw icon
		iconSize := 16.0
		iconY := task.Y + (task.Height-iconSize)/2

		// Measure text to determine if we can center icon+text
		textWidth, textHeight := render.MeasureText(ctx, task.Title, "sans 9", 0)
		totalWidth := iconSize + 4 + float64(textWidth)

		var iconX, textX float64
		maxTextWidth := int(task.Width - 4 - iconSize - 4 - 4)

		// Center icon+text if it fits, otherwise align left
		if totalWidth < task.Width-8 {
			// Center icon+text
			iconX = task.X + (task.Width-totalWidth)/2
			textX = iconX + iconSize + 4
		} else {
			// Align left
			iconX = task.X + 4
			textX = iconX + iconSize + 4
		}

		if task.IconW > 0 {
			ctx.DrawARGB(task.Icon, task.IconW, task.IconH, iconX, iconY, iconSize, iconSize)
		} else {
			render.DrawIcon(ctx, iconX, iconY, iconSize, iconSize, nil)
		}

		// Draw text
		textY := task.Y + (task.Height-float64(textHeight))/2
		render.DrawText(ctx, task.Title, textX, textY, "sans 9", TextColor(),
			maxTextWidth, render.EllipsizeEnd, render.AlignLeft)
	}
}

func (p *Panel) renderTray(ctx *render.Context) {
	if len(p.Tray.Icons) == 0 {
		return
	}

	// Draw tray background
	render.DrawBox(ctx, p.Tray.X, p.Tray.Y, p.Tray.Width, p.Tray.Height,
		TrayBg(), nil, 0, 3.0)

	// Draw icons
	for _, icon := range p.Tray.Icons {
		if icon.IconW > 0 {
			ctx.DrawARGB(icon.Icon, icon.IconW, icon.IconH, icon.X, icon.Y, icon.Width, icon.Height)
		} else {
			render.DrawIcon(ctx, icon.X, icon.Y, icon.Width, icon.Height, nil)
		}
	}
}

func (p *Panel) renderClock(ctx *render.Context) {
	// Draw time
	timeY := p.Clock.Y + 2
	render.DrawText(ctx, p.Clock.Time, p.Clock.X+1, timeY, ClockTimeFont, TextColor(),
		int(p.Clock.Width-2), render.EllipsizeNone, render.AlignCenter)

	// Draw date
	dateY := timeY + 12
	render.DrawText(ctx, p.Clock.Date, p.Clock.X+1, dateY, ClockDateFont, TextColor(),
		int(p.Clock.Width-2), render.EllipsizeNone, render.AlignCenter)
}

// HandleMouseMove handles mouse move events for hover states
func (p *Panel) HandleMouseMove(x, y float64) {
	// Update task hover states
	for _, task := range p.Taskbar.Tasks {
		task.Hover = false
		if x >= task.X && x < task.X+task.Width &&
			y >= task.Y && y < task.Y+task.Height {
			task.Hover = true
		}
	}

	// Update tray icon hover states
	for _, icon := range p.Tray.Icons {
		icon.Hover = false
		if x >= icon.X && x < icon.X+icon.Width &&
			y >= icon.Y && y < icon.Y+icon.Height {
			icon.Hover = true
		}
	}
}

// HandleMouseClick handles mouse click events
func (p *Panel) HandleMouseClick(x, y float64, button int) {
	// Check task buttons
	if task := p.FindTaskAtPosition(x, y); task != nil {
		if button == 3 && p.Callbacks.OnTaskRightClick != nil {
			p.Callbacks.OnTaskRightClick(task)
		} else if p.Callbacks.OnTaskClick != nil {
			p.Callbacks.OnTaskClick(task, button)
		}
		return
	}

	// Check tray icons
	if icon := p.FindTrayIconAtPosition(x, y); icon != nil {
		if button == 3 && p.Callbacks.OnTrayRightClick != nil {
			p.Callbacks.OnTrayRightClick(icon)
		} else if p.Callbacks.OnTrayClick != nil {
			p.Callbacks.OnTrayClick(icon, button)
		}
		return
	}
}

// HandleMouseScroll handles mouse scroll events
func (p *Panel) HandleMouseScroll(x, y float64, direction int) {
	// Check task buttons for scroll
	if task := p.FindTaskAtPosition(x, y); task != nil {
		if p.Callbacks.OnTaskScroll != nil {
			p.Callbacks.OnTaskScroll(task, direction)
		}
		return
	}
}
