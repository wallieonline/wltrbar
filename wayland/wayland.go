package wayland

/*
#cgo pkg-config: wayland-client
#include <stdint.h>
#include <stdlib.h>
#include "bar.h"
*/
import "C"

import (
	"errors"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

type ToplevelEvent int

const (
	TopNew ToplevelEvent = iota
	TopTitle
	TopAppID
	TopState
	TopDone
	TopClosed
)

type PointerEvent int

const (
	PtrEnter PointerEvent = iota
	PtrLeave
	PtrMotion
	PtrPress
	PtrRelease
	PtrScroll // button: 1 = down, 2 = up
)

type Handler struct {
	Configure      func(outputID, w, h int)
	Closed         func(outputID int)
	Fatal          func()
	Toplevel       func(id uint32, ev ToplevelEvent, s string, state uint32)
	ToplevelOutput func(id uint32, outputID int, enter bool)
	Pointer        func(outputID int, ev PointerEvent, x, y int, button uint32)

	MenuConfigure func()
	MenuClosed    func()
	MenuPointer   func(ev PointerEvent, x, y int, button uint32)
}

var (
	mu sync.Mutex
	hd Handler
)

func SetHandler(h Handler) { mu.Lock(); hd = h; mu.Unlock() }

func handler() Handler { mu.Lock(); defer mu.Unlock(); return hd }

//export goOnConfigure
func goOnConfigure(outputID, w, h C.int) {
	if f := handler().Configure; f != nil {
		f(int(outputID), int(w), int(h))
	}
}

//export goOnClosed
func goOnClosed(outputID C.int) {
	if f := handler().Closed; f != nil {
		f(int(outputID))
	}
}

//export goOnFatal
func goOnFatal() {
	if f := handler().Fatal; f != nil {
		f()
	}
}

//export goOnToplevel
func goOnToplevel(id C.uint32_t, ev C.int, s *C.char, state C.uint32_t) {
	if f := handler().Toplevel; f != nil {
		var str string
		if s != nil {
			str = C.GoString(s)
		}
		f(uint32(id), ToplevelEvent(ev), str, uint32(state))
	}
}

//export goOnToplevelOutput
func goOnToplevelOutput(id C.uint32_t, outputID C.int, enter C.int) {
	if f := handler().ToplevelOutput; f != nil {
		f(uint32(id), int(outputID), enter != 0)
	}
}

//export goOnPointer
func goOnPointer(outputID C.int, ev C.int, x, y C.int, button C.uint32_t) {
	if f := handler().Pointer; f != nil {
		f(int(outputID), PointerEvent(ev), int(x), int(y), uint32(button))
	}
}

//export goOnMenuConfigure
func goOnMenuConfigure() {
	if f := handler().MenuConfigure; f != nil {
		f()
	}
}

//export goOnMenuClosed
func goOnMenuClosed() {
	if f := handler().MenuClosed; f != nil {
		f()
	}
}

//export goOnMenuPointer
func goOnMenuPointer(ev C.int, x, y C.int, button C.uint32_t) {
	if f := handler().MenuPointer; f != nil {
		f(PointerEvent(ev), int(x), int(y), uint32(button))
	}
}

// MenuOpen opens a popup of w x h above the bar of the given output with its bottom-left corner at bar x position x.
func MenuOpen(outputID, x, w, h int) error {
	if C.bar_menu_open(C.int(outputID), C.int(x), C.int(w), C.int(h)) < 0 {
		return errors.New("cannot open popup menu")
	}
	return nil
}

func MenuClose()  { C.bar_menu_close() }
func MenuCommit() { C.bar_menu_commit() }

// MenuBuffer returns the popup's SHM pixels (ARGB8888).
func MenuBuffer() (pix []byte, w, h, stride int) {
	p := C.bar_menu_data()
	w, h = int(C.bar_menu_width()), int(C.bar_menu_height())
	if p == nil || w <= 0 || h <= 0 {
		return nil, 0, 0, 0
	}
	stride = w * 4
	return unsafe.Slice((*byte)(unsafe.Pointer(p)), stride*h), w, h, stride
}

func Connect() error {
	switch rc := C.bar_connect(); rc {
	case 0:
		return nil
	case -1:
		return errors.New("cannot connect to Wayland display")
	case -2:
		return errors.New("compositor lacks wl_compositor, wl_shm or zwlr_layer_shell_v1")
	default:
		return errors.New("wayland connect failed with unknown error")
	}
}

func Disconnect() { C.bar_disconnect() }

func Create(height int) error {
	if C.bar_create(C.int(height)) < 0 {
		return errors.New("roundtrip failed")
	}
	return nil
}

func Activate(id uint32) { C.bar_activate(C.uint32_t(id)) }

func Minimize(id uint32)   { C.bar_toplevel_action(C.uint32_t(id), C.int(0)) }
func Unminimize(id uint32) { C.bar_toplevel_action(C.uint32_t(id), C.int(1)) }
func Close(id uint32)      { C.bar_toplevel_action(C.uint32_t(id), C.int(2)) }

func Commit(outputID int) { C.bar_commit(C.int(outputID)) }

func NumOutputs() int { return int(C.bar_num_outputs()) }

// Buffer returns the SHM pixel memory (ARGB8888) as a Go slice. Valid until the next Configure.
func Buffer(outputID int) (pix []byte, w, h, stride int) {
	o := C.int(outputID)
	p := C.bar_data(o)
	w, h, stride = int(C.bar_width(o)), int(C.bar_height(o)), int(C.bar_stride(o))
	if p == nil || w <= 0 || h <= 0 || stride < w*4 {
		return nil, 0, 0, 0
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(p)), stride*h), w, h, stride
}

// Run dispatches Wayland events. After every wake-up (event, wake fd or timeoutMs elapsed) tick is called;
// Run returns when tick returns false.
func Run(wake int, timeoutMs int, tick func() bool) error {
	fd := int32(C.bar_fd())
	fds := []unix.PollFd{
		{Fd: fd, Events: unix.POLLIN},
		{Fd: int32(wake), Events: unix.POLLIN},
	}
	for {
		for C.bar_prepare_read() != 0 {
			if C.bar_dispatch_pending() < 0 {
				return errors.New("wayland dispatch error")
			}
		}
		if C.bar_flush() < 0 {
			C.bar_cancel_read()
			return errors.New("wayland flush error")
		}
		fds[0].Revents = 0
		fds[1].Revents = 0
		_, err := unix.Poll(fds, timeoutMs)
		if err != nil {
			C.bar_cancel_read()
			if err == unix.EINTR {
				continue
			}
			return err
		}
		if fds[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
			C.bar_cancel_read()
			return errors.New("wayland display connection closed")
		}
		if fds[0].Revents&unix.POLLIN != 0 {
			if C.bar_read_events() < 0 {
				return errors.New("wayland read error")
			}
		} else {
			C.bar_cancel_read()
		}
		if C.bar_dispatch_pending() < 0 {
			return errors.New("wayland dispatch error")
		}
		if !tick() {
			return nil
		}
	}
}
