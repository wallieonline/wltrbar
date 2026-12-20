package ui

import (
	"image/color"

	"github.com/developer/wltrbar/internal/render"
)

const (
	MenuItemHeight = 24
	MenuSepHeight  = 7
	MenuWidth      = 150
	MenuMaxWidth   = 480
	menuPadding    = 1
	menuTextX      = 22
	menuTextRight  = 22
)

type MenuItem struct {
	Label     string
	Action    func()
	Separator bool
	Disabled  bool
	Check     int // 0 none, 1 checkmark, 2 radio
	Checked   bool
	Submenu   bool
}

type Menu struct {
	Items []MenuItem
	Hover int
	Width int
}

func NewMenu(items ...MenuItem) *Menu { return &Menu{Items: items, Hover: -1, Width: MenuWidth} }

func (it MenuItem) height() int {
	if it.Separator {
		return MenuSepHeight
	}
	return MenuItemHeight
}

func (it MenuItem) selectable() bool { return !it.Separator && !it.Disabled }

// Fit sets the width from the widest label (needs a scratch surface for text measuring)
func (m *Menu) Fit() {
	surf, err := render.NewImageSurface(make([]byte, 4), 1, 1)
	if err != nil {
		return
	}
	defer surf.Destroy()
	ctx := surf.NewContext()
	defer ctx.Destroy()
	w := MenuWidth
	for _, it := range m.Items {
		if it.Separator {
			continue
		}
		tw, _ := render.MeasureText(ctx, it.Label, TaskFont, 0)
		if need := tw + menuTextX + menuTextRight + 2*menuPadding; need > w {
			w = need
		}
	}
	m.Width = min(w, MenuMaxWidth)
}

func (m *Menu) Size() (w, h int) {
	h = 2 * menuPadding
	for _, it := range m.Items {
		h += it.height()
	}
	if m.Width == 0 {
		m.Width = MenuWidth
	}
	return m.Width, h
}

// ItemAt returns the index of the selectable item at y, or -1
func (m *Menu) ItemAt(y int) int {
	top := menuPadding
	for i, it := range m.Items {
		if y >= top && y < top+it.height() {
			if it.selectable() {
				return i
			}
			return -1
		}
		top += it.height()
	}
	return -1
}

func (m *Menu) Render(ctx *render.Context) {
	w, h := m.Size()
	textColor := TextColor()
	disabled := color.NRGBA{R: 0x88, G: 0x88, B: 0x88, A: 0xff}
	render.DrawBox(ctx, 0.5, 0.5, float64(w)-1, float64(h)-1, PanelBg(), color.NRGBA{R: 0x99, G: 0x99, B: 0x99, A: 0xff}, 1, 0)
	y := float64(menuPadding)
	for i, it := range m.Items {
		ih := float64(it.height())
		if it.Separator {
			render.DrawBox(ctx, 4, y+ih/2, float64(w-8), 1, color.NRGBA{R: 0xbb, G: 0xbb, B: 0xbb, A: 0xff}, nil, 0, 0)
			y += ih
			continue
		}
		if i == m.Hover {
			render.DrawBox(ctx, menuPadding, y, float64(w-2*menuPadding), ih, TaskDefaultHover(), nil, 0, 0)
		}
		c := color.Color(textColor)
		if it.Disabled {
			c = disabled
		}
		_, th := render.MeasureText(ctx, it.Label, TaskFont, 0)
		ty := y + (ih-float64(th))/2
		if it.Check != 0 && it.Checked {
			mark := "✓"
			if it.Check == 2 {
				mark = "●"
			}
			render.DrawText(ctx, mark, 7, ty, TaskFont, c, 14, render.EllipsizeNone, render.AlignLeft)
		}
		render.DrawText(ctx, it.Label, menuTextX, ty, TaskFont, c, w-menuTextX-menuTextRight, render.EllipsizeEnd, render.AlignLeft)
		if it.Submenu {
			render.DrawText(ctx, "›", float64(w-menuTextRight+8), ty, TaskFont, c, 12, render.EllipsizeNone, render.AlignLeft)
		}
		y += ih
	}
}
