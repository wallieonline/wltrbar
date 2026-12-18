// Package render provides helper functions for drawing UI elements.
package render

import (
	"image/color"
	"math"
)

// DrawBox draws a rounded rectangle with fill and border
func DrawBox(ctx *Context, x, y, width, height float64, fillColor, borderColor color.Color, borderWidth float64, rounded float64) {
	ctx.Save()
	defer ctx.Restore()

	// Draw rounded rectangle path
	drawRoundedRect(ctx, x, y, width, height, rounded)

	// Fill
	if fillColor != nil {
		if nrgba, ok := fillColor.(color.NRGBA); ok {
			r, g, b, a := NRGBAToCairo(nrgba)
			ctx.SetSourceRGBA(r, g, b, a)
		} else {
			r, g, b, a := fillColor.RGBA()
			ctx.SetSourceRGBA(float64(r)/65535.0, float64(g)/65535.0, float64(b)/65535.0, float64(a)/65535.0)
		}
		ctx.Fill()
	}

	// Stroke border
	if borderColor != nil && borderWidth > 0 {
		drawRoundedRect(ctx, x, y, width, height, rounded)
		if nrgba, ok := borderColor.(color.NRGBA); ok {
			r, g, b, a := NRGBAToCairo(nrgba)
			ctx.SetSourceRGBA(r, g, b, a)
		} else {
			r, g, b, a := borderColor.RGBA()
			ctx.SetSourceRGBA(float64(r)/65535.0, float64(g)/65535.0, float64(b)/65535.0, float64(a)/65535.0)
		}
		ctx.SetLineWidth(borderWidth)
		ctx.Stroke()
	}
}

// drawRoundedRect draws a rounded rectangle path
func drawRoundedRect(ctx *Context, x, y, width, height, radius float64) {
	if radius <= 0 {
		ctx.Rectangle(x, y, width, height)
		return
	}

	// Limit radius to half the smaller dimension
	radius = math.Min(radius, math.Min(width/2, height/2))

	ctx.MoveTo(x+radius, y)
	ctx.LineTo(x+width-radius, y)
	// Top-right corner
	ctx.Arc(x+width-radius, y+radius, radius, -math.Pi/2, 0)
	ctx.LineTo(x+width, y+height-radius)
	// Bottom-right corner
	ctx.Arc(x+width-radius, y+height-radius, radius, 0, math.Pi/2)
	ctx.LineTo(x+radius, y+height)
	// Bottom-left corner
	ctx.Arc(x+radius, y+height-radius, radius, math.Pi/2, math.Pi)
	ctx.LineTo(x, y+radius)
	// Top-left corner
	ctx.Arc(x+radius, y+radius, radius, math.Pi, 3*math.Pi/2)
	ctx.ClosePath()
}

// DrawText draws text at the specified position with the given font and color
func DrawText(ctx *Context, text string, x, y float64, fontDesc string, textColor color.Color, maxWidth int, ellipsize EllipsizeMode, align Alignment) {
	ctx.Save()
	defer ctx.Restore()

	layout := ctx.NewPangoLayout()
	defer layout.Destroy()

	layout.SetText(text)
	if maxWidth > 0 {
		layout.SetWidth(maxWidth * PANGO_SCALE)
	}
	layout.SetEllipsize(ellipsize)
	layout.SetAlignment(align)

	fd := FontDescriptionFromString(fontDesc)
	defer fd.Destroy()
	layout.SetFontDescription(fd)

	ctx.SetPangoLayout(layout)

	// Set text color
	if nrgba, ok := textColor.(color.NRGBA); ok {
		r, g, b, a := NRGBAToCairo(nrgba)
		ctx.SetSourceRGBA(r, g, b, a)
	} else {
		r, g, b, a := textColor.RGBA()
		ctx.SetSourceRGBA(float64(r)/65535.0, float64(g)/65535.0, float64(b)/65535.0, float64(a)/65535.0)
	}

	ctx.MoveTo(x, y)
	ctx.ShowPangoLayout(layout)
}

// MeasureText returns the width and height of text with the given font
func MeasureText(ctx *Context, text string, fontDesc string, maxWidth int) (width, height int) {
	layout := ctx.NewPangoLayout()
	defer layout.Destroy()

	layout.SetText(text)
	if maxWidth > 0 {
		layout.SetWidth(maxWidth * PANGO_SCALE)
	}

	fd := FontDescriptionFromString(fontDesc)
	defer fd.Destroy()
	layout.SetFontDescription(fd)

	w, h := layout.GetSize()
	// Convert from Pango units to pixels
	return w / PANGO_SCALE, h / PANGO_SCALE
}

// DrawIcon draws an icon at the specified position (placeholder for now)
// This will be implemented later with actual icon rendering
func DrawIcon(ctx *Context, x, y, width, height float64, iconData []byte) {
	// Placeholder: draw a simple rectangle
	// TODO: Implement actual icon rendering from PNG/XPM/ARGB data
	ctx.Save()
	defer ctx.Restore()

	ctx.Rectangle(x, y, width, height)
	ctx.SetSourceRGBA(0.5, 0.5, 0.5, 1.0)
	ctx.Fill()
}

const PANGO_SCALE = 1024 // PANGO_SCALE constant
