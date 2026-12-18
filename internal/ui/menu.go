package ui

import (
	"image/color"

	"github.com/developer/wltrbar/internal/render"
)

const (
	MenuItemHeight = 24
	MenuWidth      = 150
	menuPadding    = 1
)

// MenuItem is one entry of a popup menu
type MenuItem struct {
	Label  string
	Action func()
}

// Menu is a simple popup menu
type Menu struct {
	Items []MenuItem
	Hover int
}

func NewMenu(items ...MenuItem) *Menu { return &Menu{Items: items, Hover: -1} }

// Size returns the menu size in pixels
func (m *Menu) Size() (w, h int) {
	return MenuWidth, len(m.Items)*MenuItemHeight + 2*menuPadding
}

// ItemAt returns the index of the item at y, or -1
func (m *Menu) ItemAt(y int) int {
	i := (y - menuPadding) / MenuItemHeight
	if y < menuPadding || i < 0 || i >= len(m.Items) {
		return -1
	}
	return i
}

// Render draws the menu
func (m *Menu) Render(ctx *render.Context) {
	w, h := m.Size()
	render.DrawBox(ctx, 0.5, 0.5, float64(w)-1, float64(h)-1, PanelBg(), color.NRGBA{R: 0x99, G: 0x99, B: 0x99, A: 0xff}, 1, 0)
	for i, it := range m.Items {
		y := float64(menuPadding + i*MenuItemHeight)
		if i == m.Hover {
			render.DrawBox(ctx, menuPadding, y, float64(w-2*menuPadding), MenuItemHeight, TaskDefaultHover(), nil, 0, 0)
		}
		_, th := render.MeasureText(ctx, it.Label, TaskFont, 0)
		render.DrawText(ctx, it.Label, 8, y+float64(MenuItemHeight-th)/2, TaskFont, TextColor(),
			w-16, render.EllipsizeEnd, render.AlignLeft)
	}
}
