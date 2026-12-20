// Package ui contains hardcoded theme constants for tint2-go, based on the original tint2rc configuration.
package ui

import "image/color"

const (
	PanelPosition    = "bottom"
	PanelHeight      = 32
	PanelPaddingX    = 4
	PanelPaddingY    = 2
	PanelSpacing     = 4
	PanelBgColor     = 0xffeeeeee
	PanelBorderColor = 0xffbbbbbb
	PanelBorderWidth = 1
	PanelRounded     = 0
)

const (
	TaskbarPaddingX = 0
	TaskbarPaddingY = 0
	TaskbarSpacing  = 2
)

const (
	TaskMaxWidth        = 140
	TaskMaxHeight       = 35
	TaskPaddingX        = 4
	TaskPaddingY        = 3
	TaskIconTextSpacing = 4
	TaskFont            = "sans 9"
	TaskTextColor       = 0xff222222
	TaskCentered        = true
)

const (
	TaskBgDefault      = 0xffeeeeee
	TaskBorderDefault  = 0xffeeeeee
	TaskHoverDefault   = 0xffcccccc
	TaskPressedDefault = 0xffcccccc
	TaskRounded        = 5

	TaskBgActive            = 0xffdddddd
	TaskBorderActive        = 0xff999999
	TaskHoverActive         = 0xffeeeeee
	TaskBorderHoverActive   = 0xffaaaaaa
	TaskPressedActive       = 0xffcccccc
	TaskBorderPressedActive = 0xff999999

	TaskBgUrgent     = 0xffaa4400
	TaskBorderUrgent = 0xffaa7733
)

const (
	TrayPaddingX    = 4
	TrayPaddingY    = 0
	TraySpacing     = 2
	TrayIconSize    = 22
	TrayBgColor     = 0xffdddddd
	TrayBorderWidth = 0
	TrayRounded     = 3
)

const (
	ClockPaddingX  = 1
	ClockPaddingY  = 0
	ClockTimeFont  = "sans bold 8"
	ClockDateFont  = "sans 7"
	ClockTextColor = 0xff222222
)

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
