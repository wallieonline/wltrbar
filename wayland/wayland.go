package wayland

/*
#cgo pkg-config: wayland-client
#include <stdint.h>
#include <stdlib.h>
#include <poll.h>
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
	Configure func(w, h int)
	Closed    func()
	Toplevel  func(id uint32, ev ToplevelEvent, s string, state uint32)
	Pointer   func(ev PointerEvent, x, y int, button uint32)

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
func goOnConfigure(w, h C.int) {
	if f := handler().Configure; f != nil {
		f(int(w), int(h))
	}
}

//export goOnClosed
func goOnClosed() {
	if f := handler().Closed; f != nil {
		f()
	}
}

//export goOnToplevel
func goOnToplevel(id C.uint32_t, ev C.int, s *C.char, state C.uint32_t) {
	if f := handler().Toplevel; f != nil {
		f(uint32(id), ToplevelEvent(ev), C.GoString(s), uint32(state))
	}
}

//export goOnPointer
func goOnPointer(ev C.int, x, y C.int, button C.uint32_t) {
	if f := handler().Pointer; f != nil {
		f(PointerEvent(ev), int(x), int(y), uint32(button))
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

// MenuOpen opens a popup of w x h above the bar with its bottom-left corner at bar x position x.
func MenuOpen(x, w, h int) error {
	if C.bar_menu_open(C.int(x), C.int(w), C.int(h)) < 0 {
		return errors.New("cannot open popup menu")
	}
	return nil
}

func MenuClose()  { C.bar_menu_close() }
func MenuCommit() { C.bar_menu_commit() }

// MenuBuffer returns the popup's SHM pixels (ARGB8888).
func MenuBuffer() (pix []byte, w, h, stride int) {
	p := C.bar_menu_data()
	if p == nil {
		return nil, 0, 0, 0
	}
	w, h = int(C.bar_menu_width()), int(C.bar_menu_height())
	return unsafe.Slice((*byte)(unsafe.Pointer(p)), w*4*h), w, h, w * 4
}

func Connect() error {
	switch C.bar_connect() {
	case -1:
		return errors.New("cannot connect to Wayland display")
	case -2:
		return errors.New("compositor lacks wl_compositor, wl_shm or zwlr_layer_shell_v1")
	}
	return nil
}

func Disconnect() { C.bar_disconnect() }

func Create(height int) error {
	if C.bar_create(C.int(height)) < 0 {
		return errors.New("roundtrip failed")
	}
	return nil
}

func Activate(id uint32) { C.bar_activate(C.uint32_t(id)) }

func Minimize(id uint32)   { C.bar_toplevel_action(C.uint32_t(id), 0) }
func Unminimize(id uint32) { C.bar_toplevel_action(C.uint32_t(id), 1) }
func Close(id uint32)      { C.bar_toplevel_action(C.uint32_t(id), 2) }

func Commit() { C.bar_commit() }

// Buffer returns the SHM pixel memory (ARGB8888) as a Go slice. Valid until the next Configure.
func Buffer() (pix []byte, w, h, stride int) {
	p := C.bar_data()
	if p == nil {
		return nil, 0, 0, 0
	}
	w, h, stride = int(C.bar_width()), int(C.bar_height()), int(C.bar_stride())
	return unsafe.Slice((*byte)(unsafe.Pointer(p)), stride*h), w, h, stride
}

// Run dispatches Wayland events. After every wake-up (event, wake fd or timeoutMs elapsed) tick is called;
// Run returns when tick returns false.
func Run(wake int, timeoutMs int, tick func() bool) error {
	fd := int32(C.bar_fd())
	for {
		for C.bar_prepare_read() != 0 {
			C.bar_dispatch_pending()
		}
		C.bar_flush()
		fds := []unix.PollFd{{Fd: fd, Events: unix.POLLIN}, {Fd: int32(wake), Events: unix.POLLIN}}
		_, err := unix.Poll(fds, timeoutMs)
		if err != nil && err != unix.EINTR {
			C.bar_cancel_read()
			return err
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
