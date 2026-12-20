# wltrbar (WIP - Version 0.2)

A tint2-style bar for wlroots-based Wayland compositors (labwc, sway, ...).
C handles the Wayland protocol, Go handles layout and Cairo/Pango rendering, CGo connects them.

## Features

- Bottom panel via `wlr-layer-shell` with an exclusive zone
- Taskbar via `wlr-foreign-toplevel-management`, with app icons (PNG and SVG, via `.desktop` files and icon themes)
- System tray (StatusNotifierItem over D-Bus) and a clock

## Mouse

| Action on a task button | Result |
|---|---|
| Left click | Raise the window; minimize it if it is already active |
| Right click | Popup menu: Minimize / Restore, Close |
| Scroll | Switch to the next / previous window |

Tray icons: left click activates the item, right click shows its menu. Items that export a dbusmenu
(`com.canonical.dbusmenu`) get a native popup with checkmarks, radio items, separators and submenus
(submenus replace the popup, with a "Back" entry); other items are asked for their own `ContextMenu`.
Icons are refreshed on `NewIcon`, `NewAttentionIcon` and `NewStatus`. Menu items fire on button release;
clicking the bar while a menu is open closes it.

## Requirements

Go 1.22+, a C compiler, `pkg-config`, and the development packages for
`wayland-client`, `cairo`, `pangocairo` and `librsvg-2.0`. `wayland-scanner` is only needed to regenerate protocol code.

The C code in `wayland/` is compiled automatically by `go build` (CGo); there is nothing to build separately,
and the generated protocol code is already included. To run the resulting binary on another machine, the shared
libraries `libwayland-client`, `libcairo` and `libpangocairo` must be installed there (the binary links to them dynamically).

## Build and run

    make build      # small release build -> ./wltrbar (stripped, -trimpath)
    make dev        # development build  -> ./wltrbar-dev (debug info, no optimizations)
    make run        # build and run the release binary
    make run-dev    # build and run the development binary
    make test
    make vet
    make clean

`make protocols` regenerates the protocol code in `wayland/` from the XML files in `protocol/`.

## Layout

- `wayland/` - C client (`bar.c`) and its Go wrapper (`wayland.go`); generated protocol code
- `internal/render` - Cairo/Pango wrapper and drawing helpers
- `internal/ui` - panel layout, theme constants, popup menu
- `internal/tray` - StatusNotifierWatcher and item handling
- `internal/icons` - icon lookup
- `cmd/wltrbar` - the panel

## Notes

- The tray needs a D-Bus session bus. Without one, or when another StatusNotifierWatcher is already running,
  the panel starts without a tray and prints `tray disabled: ...`.
- SVG icons are supported via librsvg. If an application has no `.desktop` file or the icon cannot be found,
  a generic application icon (e.g., "application-x-executable") is used as a fallback instead of a gray placeholder.
- Event handlers must be set with `wayland.SetHandler` before `wayland.Connect`, because the compositor
  announces existing windows during the initial roundtrips.
- No Go pointers are passed to C; callbacks use integers and C strings only.
