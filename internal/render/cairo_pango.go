// Package render provides a thin CGo wrapper around Cairo and Pango for rendering.
package render

/*
#cgo pkg-config: pangocairo cairo
#include <cairo.h>
#include <pango/pangocairo.h>
#include <stdlib.h>
#include <string.h>
*/
import "C"
import (
	"image/color"
	"runtime"
	"unsafe"
)

type Surface struct {
	ptr *C.cairo_surface_t
	Ptr unsafe.Pointer
}

type Context struct {
	ptr *C.cairo_t
}

type Layout struct {
	ptr *C.PangoLayout
}

type FontDescription struct {
	ptr *C.PangoFontDescription
}

func NewImageSurface(data []byte, width, height int) (*Surface, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if len(data) < width*height*4 {
		return nil, &CairoError{"insufficient data buffer"}
	}

	stride := C.cairo_format_stride_for_width(C.CAIRO_FORMAT_ARGB32, C.int(width))
	ptr := C.cairo_image_surface_create_for_data(
		(*C.uchar)(&data[0]),
		C.CAIRO_FORMAT_ARGB32,
		C.int(width),
		C.int(height),
		stride,
	)
	if ptr == nil {
		return nil, &CairoError{"failed to create image surface"}
	}
	return &Surface{ptr: ptr}, nil
}

// NewXlibSurface creates a new cairo xlib surface for rendering to an X11 window
// This is a placeholder - full implementation requires X11 display pointer
func NewXlibSurface(display uintptr, drawable uint32, width, height int) (*Surface, error) {
	data := make([]byte, width*height*4)
	return NewImageSurface(data, width, height)
}

func (s *Surface) Flush() {
	C.cairo_surface_flush(s.ptr)
}

func (s *Surface) NewContext() *Context {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var surfacePtr *C.cairo_surface_t
	if s.Ptr != nil {
		surfacePtr = (*C.cairo_surface_t)(s.Ptr)
	} else {
		surfacePtr = s.ptr
	}

	ptr := C.cairo_create(surfacePtr)
	if ptr == nil {
		return nil
	}
	C.cairo_set_antialias(ptr, C.CAIRO_ANTIALIAS_DEFAULT)
	return &Context{ptr: ptr}
}

func (s *Surface) Destroy() {
	if s.ptr != nil {
		C.cairo_surface_destroy((*C.cairo_surface_t)(s.ptr))
		s.ptr = nil
	}
}

func (c *Context) Destroy() {
	if c.ptr != nil {
		C.cairo_destroy(c.ptr)
		c.ptr = nil
	}
}

func (c *Context) SetSourceRGBA(r, g, b, a float64) {
	C.cairo_set_source_rgba(c.ptr, C.double(r), C.double(g), C.double(b), C.double(a))
}

func (c *Context) SetLineWidth(width float64) {
	C.cairo_set_line_width(c.ptr, C.double(width))
}

func (c *Context) Paint() {
	C.cairo_paint(c.ptr)
}

func (c *Context) Fill() {
	C.cairo_fill(c.ptr)
}

func (c *Context) Stroke() {
	C.cairo_stroke(c.ptr)
}

func (c *Context) Rectangle(x, y, width, height float64) {
	C.cairo_rectangle(c.ptr, C.double(x), C.double(y), C.double(width), C.double(height))
}

func (c *Context) MoveTo(x, y float64) {
	C.cairo_move_to(c.ptr, C.double(x), C.double(y))
}

func (c *Context) LineTo(x, y float64) {
	C.cairo_line_to(c.ptr, C.double(x), C.double(y))
}

func (c *Context) ClosePath() {
	C.cairo_close_path(c.ptr)
}

func (c *Context) Arc(xc, yc, radius, angle1, angle2 float64) {
	C.cairo_arc(c.ptr, C.double(xc), C.double(yc), C.double(radius), C.double(angle1), C.double(angle2))
}

func (c *Context) Save() {
	C.cairo_save(c.ptr)
}

func (c *Context) Restore() {
	C.cairo_restore(c.ptr)
}

func (c *Context) NewPangoLayout() *Layout {
	ptr := C.pango_cairo_create_layout(c.ptr)
	if ptr == nil {
		return nil
	}
	return &Layout{ptr: ptr}
}

func (c *Context) SetPangoLayout(layout *Layout) {
	C.pango_cairo_update_layout(c.ptr, layout.ptr)
}

func (c *Context) ShowPangoLayout(layout *Layout) {
	C.pango_cairo_show_layout(c.ptr, layout.ptr)
}

func (l *Layout) SetText(text string) {
	cstr := C.CString(text)
	defer C.free(unsafe.Pointer(cstr))
	C.pango_layout_set_text(l.ptr, cstr, C.int(-1))
}

// SetWidth sets the width of the layout (in Pango units)
func (l *Layout) SetWidth(width int) {
	C.pango_layout_set_width(l.ptr, C.int(width))
}

func (l *Layout) SetEllipsize(mode EllipsizeMode) {
	C.pango_layout_set_ellipsize(l.ptr, C.PangoEllipsizeMode(mode))
}

func (l *Layout) SetAlignment(align Alignment) {
	C.pango_layout_set_alignment(l.ptr, C.PangoAlignment(align))
}

// GetSize returns the size of the layout in Pango units
func (l *Layout) GetSize() (width, height int) {
	var w, h C.int
	C.pango_layout_get_size(l.ptr, &w, &h)
	return int(w), int(h)
}

func (l *Layout) SetFontDescription(fd *FontDescription) {
	C.pango_layout_set_font_description(l.ptr, fd.ptr)
}

func (l *Layout) Destroy() {
	if l.ptr != nil {
		C.g_object_unref(C.gpointer(l.ptr))
		l.ptr = nil
	}
}

func FontDescriptionFromString(str string) *FontDescription {
	cstr := C.CString(str)
	defer C.free(unsafe.Pointer(cstr))
	ptr := C.pango_font_description_from_string(cstr)
	if ptr == nil {
		return nil
	}
	return &FontDescription{ptr: ptr}
}

func (fd *FontDescription) Destroy() {
	if fd.ptr != nil {
		C.pango_font_description_free(fd.ptr)
		fd.ptr = nil
	}
}

type EllipsizeMode int

const (
	EllipsizeNone   EllipsizeMode = C.PANGO_ELLIPSIZE_NONE
	EllipsizeStart  EllipsizeMode = C.PANGO_ELLIPSIZE_START
	EllipsizeMiddle EllipsizeMode = C.PANGO_ELLIPSIZE_MIDDLE
	EllipsizeEnd    EllipsizeMode = C.PANGO_ELLIPSIZE_END
)

type Alignment int

const (
	AlignLeft   Alignment = C.PANGO_ALIGN_LEFT
	AlignCenter Alignment = C.PANGO_ALIGN_CENTER
	AlignRight  Alignment = C.PANGO_ALIGN_RIGHT
)

type CairoError struct {
	Message string
}

func (e *CairoError) Error() string {
	return e.Message
}

// NRGBAToCairo converts Go NRGBA color to Cairo RGBA (premultiplied alpha)
func NRGBAToCairo(c color.NRGBA) (r, g, b, a float64) {
	r = float64(c.R) / 255.0
	g = float64(c.G) / 255.0
	b = float64(c.B) / 255.0
	a = float64(c.A) / 255.0
	return
}

// DrawARGB draws premultiplied native-endian ARGB32 pixels (srcW x srcH) scaled into the given rectangle.
func (c *Context) DrawARGB(data []byte, srcW, srcH int, x, y, w, h float64) {
	if srcW <= 0 || srcH <= 0 || len(data) < srcW*srcH*4 {
		return
	}
	img := C.cairo_image_surface_create(C.CAIRO_FORMAT_ARGB32, C.int(srcW), C.int(srcH))
	defer C.cairo_surface_destroy(img)
	stride := int(C.cairo_image_surface_get_stride(img))
	C.cairo_surface_flush(img)
	dst := unsafe.Slice((*byte)(unsafe.Pointer(C.cairo_image_surface_get_data(img))), stride*srcH)
	for row := 0; row < srcH; row++ {
		copy(dst[row*stride:row*stride+srcW*4], data[row*srcW*4:(row+1)*srcW*4])
	}
	C.cairo_surface_mark_dirty(img)
	C.cairo_save(c.ptr)
	C.cairo_translate(c.ptr, C.double(x), C.double(y))
	C.cairo_scale(c.ptr, C.double(w/float64(srcW)), C.double(h/float64(srcH)))
	C.cairo_set_source_surface(c.ptr, img, 0, 0)
	C.cairo_paint(c.ptr)
	C.cairo_restore(c.ptr)
}
