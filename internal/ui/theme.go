// Package ui contains hardcoded theme constants for tint2-go, based on the original tint2rc configuration.
package ui

import "image/color"

// Panel constants (Background 1)
const (
	PanelPosition     = "bottom"
	PanelHeight       = 32
	PanelPaddingX     = 4
	PanelPaddingY     = 2
	PanelSpacing      = 4 // Spacing between main components (Taskbar, Tray, Clock)
	PanelBgColor      = 0xffeeeeee // #eeeeee with full alpha
	PanelBorderColor  = 0xffbbbbbb // #bbbbbb with full alpha
	PanelBorderWidth  = 1
	PanelRounded      = 0
)

// Taskbar constants
const (
	TaskbarPaddingX = 0
	TaskbarPaddingY = 0
	TaskbarSpacing  = 2 // Spacing between task buttons
)

// Task button constants
const (
	TaskMaxWidth  = 140
	TaskMaxHeight = 35
	TaskPaddingX  = 4
	TaskPaddingY  = 3
	TaskIconTextSpacing = 4
	TaskFont      = "sans 8"
	TaskTextColor = 0xff222222 // #222222 with full alpha
	TaskCentered  = true
)

// Task background colors (Background 2, 3, 4)
const (
	// Default / Iconified Task (Background 2)
	TaskBgDefault     = 0xffeeeeee // #eeeeee
	TaskBorderDefault = 0xffeeeeee // #eeeeee
	TaskHoverDefault  = 0xffcccccc // #cccccc (hover border)
	TaskPressedDefault = 0xffcccccc // #cccccc (pressed fill)
	TaskRounded       = 5

	// Active Task (Background 3)
	TaskBgActive     = 0xffdddddd // #dddddd
	TaskBorderActive = 0xff999999 // #999999
	TaskHoverActive  = 0xffeeeeee // #eeeeee (hover fill)
	TaskBorderHoverActive = 0xffaaaaaa // #aaaaaa (hover border)
	TaskPressedActive = 0xffcccccc // #cccccc (pressed fill)
	TaskBorderPressedActive = 0xff999999 // #999999 (pressed border)

	// Urgent Task (Background 4)
	TaskBgUrgent     = 0xffaa4400 // #aa4400
	TaskBorderUrgent = 0xffaa7733 // #aa7733
)

// System tray / Systray constants (Background 8)
const (
	TrayPaddingX = 4
	TrayPaddingY = 0
	TraySpacing  = 2 // Spacing between tray icons
	TrayIconSize = 22
	TrayBgColor  = 0xffdddddd // #dddddd
	TrayBorderWidth = 0
	TrayRounded  = 3
)

// Clock constants (Background 0 - transparent)
const (
	ClockPaddingX = 1
	ClockPaddingY = 0
	ClockTimeFont = "sans bold 8"
	ClockDateFont = "sans 7"
	ClockTextColor = 0xff222222 // #222222
)

// Color helpers
func PanelBg() color.Color {
	return color.NRGBA{R: 0xee, G: 0xee, B: 0xee, A: 0xff}
}

func PanelBorder() color.Color {
	return color.NRGBA{R: 0xbb, G: 0xbb, B: 0xbb, A: 0xff}
}

func TaskDefaultBg() color.Color {
	return color.NRGBA{R: 0xee, G: 0xee, B: 0xee, A: 0xff}
}

func TaskDefaultBorder() color.Color {
	return color.NRGBA{R: 0xee, G: 0xee, B: 0xee, A: 0xff}
}

func TaskDefaultHover() color.Color {
	return color.NRGBA{R: 0xcc, G: 0xcc, B: 0xcc, A: 0xff}
}

func TaskActiveBg() color.Color {
	return color.NRGBA{R: 0xdd, G: 0xdd, B: 0xdd, A: 0xff}
}

func TaskActiveBorder() color.Color {
	return color.NRGBA{R: 0x99, G: 0x99, B: 0x99, A: 0xff}
}

func TaskActiveHover() color.Color {
	return color.NRGBA{R: 0xee, G: 0xee, B: 0xee, A: 0xff}
}

func TaskActiveHoverBorder() color.Color {
	return color.NRGBA{R: 0xaa, G: 0xaa, B: 0xaa, A: 0xff}
}

func TaskUrgentBg() color.Color {
	return color.NRGBA{R: 0xaa, G: 0x44, B: 0x00, A: 0xff}
}

func TaskUrgentBorder() color.Color {
	return color.NRGBA{R: 0xaa, G: 0x77, B: 0x33, A: 0xff}
}

func TrayBg() color.Color {
	return color.NRGBA{R: 0xdd, G: 0xdd, B: 0xdd, A: 0xff}
}

func TextColor() color.Color {
	return color.NRGBA{R: 0x22, G: 0x22, B: 0x22, A: 0xff}
}
