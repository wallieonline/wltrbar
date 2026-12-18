#define _GNU_SOURCE
#include <stdlib.h>
#include <string.h>
#include <stdio.h>
#include <unistd.h>
#include <sys/mman.h>
#include <wayland-client.h>
#include "bar.h"
#include "xdg-shell-client.h"
#include "wlr-layer-shell-unstable-v1-client.h"
#include "wlr-foreign-toplevel-management-unstable-v1-client.h"

extern void goOnConfigure(int w, int h);
extern void goOnClosed(void);
extern void goOnToplevel(uint32_t id, int ev, char *s, uint32_t state);
extern void goOnPointer(int ev, int x, int y, uint32_t button);
extern void goOnMenuConfigure(void);
extern void goOnMenuClosed(void);
extern void goOnMenuPointer(int ev, int x, int y, uint32_t button);

struct toplevel { struct zwlr_foreign_toplevel_handle_v1 *h; uint32_t id; struct toplevel *next; };

static struct {
	struct wl_display *dpy;
	struct wl_registry *reg;
	struct wl_compositor *comp;
	struct wl_shm *shm;
	struct wl_seat *seat;
	struct wl_pointer *ptr;
	struct zwlr_layer_shell_v1 *ls;
	struct zwlr_foreign_toplevel_manager_v1 *ftm;
	struct xdg_wm_base *wm;
	struct wl_surface *msurf;
	struct xdg_surface *mxs;
	struct xdg_popup *mpop;
	struct wl_buffer *mbuf;
	uint8_t *mdata;
	size_t msize;
	int mw, mh, cur_menu;
	uint32_t serial;
	struct wl_surface *surf;
	struct zwlr_layer_surface_v1 *lsurf;
	struct wl_buffer *buf;
	uint8_t *data;
	size_t size;
	int w, h, height;
	struct toplevel *tops;
	uint32_t next_id;
} S;

static void destroy_buffer(void) {
	if (S.buf) { wl_buffer_destroy(S.buf); S.buf = NULL; }
	if (S.data) { munmap(S.data, S.size); S.data = NULL; }
}

static struct wl_buffer *shm_buffer(int w, int h, uint8_t **data, size_t *size) {
	*size = (size_t)w * h * 4;
	int fd = memfd_create("wltrbar-shm", MFD_CLOEXEC);
	if (fd < 0 || ftruncate(fd, *size) < 0) return NULL;
	void *p = mmap(NULL, *size, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
	if (p == MAP_FAILED) { close(fd); return NULL; }
	struct wl_shm_pool *pool = wl_shm_create_pool(S.shm, fd, *size);
	struct wl_buffer *b = wl_shm_pool_create_buffer(pool, 0, w, h, w * 4, WL_SHM_FORMAT_ARGB8888);
	wl_shm_pool_destroy(pool);
	close(fd);
	memset(p, 0, *size);
	*data = p;
	return b;
}

static int make_buffer(int w, int h) {
	destroy_buffer();
	S.buf = shm_buffer(w, h, &S.data, &S.size);
	if (!S.buf) return -1;
	S.w = w; S.h = h;
	return 0;
}

static void ls_configure(void *d, struct zwlr_layer_surface_v1 *s, uint32_t serial, uint32_t w, uint32_t h) {
	if (!w) w = 1024;
	if (!h) h = S.height;
	zwlr_layer_surface_v1_ack_configure(s, serial);
	if ((int)w != S.w || (int)h != S.h || !S.buf) {
		if (make_buffer(w, h) < 0) { fprintf(stderr, "bar: buffer alloc failed\n"); return; }
	}
	goOnConfigure(S.w, S.h);
}
static void ls_closed(void *d, struct zwlr_layer_surface_v1 *s) { goOnClosed(); }
static const struct zwlr_layer_surface_v1_listener ls_listener = { ls_configure, ls_closed };

/* foreign toplevel */
static struct toplevel *find_top(struct zwlr_foreign_toplevel_handle_v1 *h) {
	for (struct toplevel *t = S.tops; t; t = t->next) if (t->h == h) return t;
	return NULL;
}
static void th_title(void *d, struct zwlr_foreign_toplevel_handle_v1 *h, const char *s) {
	struct toplevel *t = find_top(h); if (t) goOnToplevel(t->id, 1, (char *)s, 0);
}
static void th_app_id(void *d, struct zwlr_foreign_toplevel_handle_v1 *h, const char *s) {
	struct toplevel *t = find_top(h); if (t) goOnToplevel(t->id, 2, (char *)s, 0);
}
static void th_noop2(void *d, struct zwlr_foreign_toplevel_handle_v1 *h, struct wl_output *o) {}
static void th_state(void *d, struct zwlr_foreign_toplevel_handle_v1 *h, struct wl_array *a) {
	struct toplevel *t = find_top(h); if (!t) return;
	uint32_t st = 0, *p;
	wl_array_for_each(p, a) if (*p < 32) st |= 1u << *p;
	goOnToplevel(t->id, 3, NULL, st);
}
static void th_done(void *d, struct zwlr_foreign_toplevel_handle_v1 *h) {
	struct toplevel *t = find_top(h); if (t) goOnToplevel(t->id, 4, NULL, 0);
}
static void th_closed(void *d, struct zwlr_foreign_toplevel_handle_v1 *h) {
	for (struct toplevel **pp = &S.tops; *pp; pp = &(*pp)->next) {
		if ((*pp)->h == h) {
			struct toplevel *t = *pp; *pp = t->next;
			goOnToplevel(t->id, 5, NULL, 0);
			zwlr_foreign_toplevel_handle_v1_destroy(h);
			free(t);
			return;
		}
	}
}
static void th_parent(void *d, struct zwlr_foreign_toplevel_handle_v1 *h, struct zwlr_foreign_toplevel_handle_v1 *p) {}
static const struct zwlr_foreign_toplevel_handle_v1_listener th_listener = {
	th_title, th_app_id, th_noop2, th_noop2, th_state, th_done, th_closed, th_parent,
};
static void ftm_toplevel(void *d, struct zwlr_foreign_toplevel_manager_v1 *m, struct zwlr_foreign_toplevel_handle_v1 *h) {
	struct toplevel *t = calloc(1, sizeof *t);
	t->h = h; t->id = ++S.next_id; t->next = S.tops; S.tops = t;
	zwlr_foreign_toplevel_handle_v1_add_listener(h, &th_listener, NULL);
	goOnToplevel(t->id, 0, NULL, 0);
}
static void ftm_finished(void *d, struct zwlr_foreign_toplevel_manager_v1 *m) {}
static const struct zwlr_foreign_toplevel_manager_v1_listener ftm_listener = { ftm_toplevel, ftm_finished };

/* pointer */
static int px, py;
static void p_enter(void *d, struct wl_pointer *p, uint32_t s, struct wl_surface *sf, wl_fixed_t x, wl_fixed_t y) {
	px = wl_fixed_to_int(x); py = wl_fixed_to_int(y);
	S.cur_menu = sf && sf == S.msurf;
	if (S.cur_menu) goOnMenuPointer(0, px, py, 0); else goOnPointer(0, px, py, 0);
}
static void p_leave(void *d, struct wl_pointer *p, uint32_t s, struct wl_surface *sf) {
	if (S.cur_menu) goOnMenuPointer(1, 0, 0, 0); else goOnPointer(1, 0, 0, 0);
	S.cur_menu = 0;
}
static void p_motion(void *d, struct wl_pointer *p, uint32_t t, wl_fixed_t x, wl_fixed_t y) {
	px = wl_fixed_to_int(x); py = wl_fixed_to_int(y);
	if (S.cur_menu) goOnMenuPointer(2, px, py, 0); else goOnPointer(2, px, py, 0);
}
static void p_button(void *d, struct wl_pointer *p, uint32_t s, uint32_t t, uint32_t b, uint32_t st) {
	if (st) S.serial = s;
	if (S.cur_menu) goOnMenuPointer(st ? 3 : 4, px, py, b); else goOnPointer(st ? 3 : 4, px, py, b);
}
static void p_axis(void *d, struct wl_pointer *p, uint32_t t, uint32_t a, wl_fixed_t v) {
	if (!S.cur_menu && a == WL_POINTER_AXIS_VERTICAL_SCROLL && v) goOnPointer(5, px, py, v > 0 ? 1 : 2);
}
static void p_frame(void *d, struct wl_pointer *p) {}
static void p_axis_source(void *d, struct wl_pointer *p, uint32_t s) {}
static void p_axis_stop(void *d, struct wl_pointer *p, uint32_t t, uint32_t a) {}
static void p_axis_discrete(void *d, struct wl_pointer *p, uint32_t a, int32_t v) {}
static const struct wl_pointer_listener p_listener = {
	p_enter, p_leave, p_motion, p_button, p_axis, p_frame, p_axis_source, p_axis_stop, p_axis_discrete,
};
static void seat_caps(void *d, struct wl_seat *s, uint32_t caps) {
	if ((caps & WL_SEAT_CAPABILITY_POINTER) && !S.ptr) {
		S.ptr = wl_seat_get_pointer(s);
		wl_pointer_add_listener(S.ptr, &p_listener, NULL);
	} else if (!(caps & WL_SEAT_CAPABILITY_POINTER) && S.ptr) {
		wl_pointer_release(S.ptr); S.ptr = NULL;
	}
}
static void seat_name(void *d, struct wl_seat *s, const char *n) {}
static const struct wl_seat_listener seat_listener = { seat_caps, seat_name };

/* popup menu */
static void wm_ping(void *d, struct xdg_wm_base *b, uint32_t serial) { xdg_wm_base_pong(b, serial); }
static const struct xdg_wm_base_listener wm_listener = { wm_ping };

void bar_menu_close(void) {
	if (S.mpop) { xdg_popup_destroy(S.mpop); S.mpop = NULL; }
	if (S.mxs) { xdg_surface_destroy(S.mxs); S.mxs = NULL; }
	if (S.msurf) { wl_surface_destroy(S.msurf); S.msurf = NULL; }
	if (S.mbuf) { wl_buffer_destroy(S.mbuf); S.mbuf = NULL; }
	if (S.mdata) { munmap(S.mdata, S.msize); S.mdata = NULL; }
	S.cur_menu = 0;
	wl_display_flush(S.dpy);
}

static void mxs_configure(void *d, struct xdg_surface *xs, uint32_t serial) {
	xdg_surface_ack_configure(xs, serial);
	goOnMenuConfigure();
}
static const struct xdg_surface_listener mxs_listener = { mxs_configure };
static void mp_configure(void *d, struct xdg_popup *p, int32_t x, int32_t y, int32_t w, int32_t h) {}
static void mp_done(void *d, struct xdg_popup *p) { bar_menu_close(); goOnMenuClosed(); }
static void mp_repositioned(void *d, struct xdg_popup *p, uint32_t t) {}
static const struct xdg_popup_listener mp_listener = { mp_configure, mp_done, mp_repositioned };

int bar_menu_open(int x, int w, int h) {
	if (!S.wm || !S.seat || !S.lsurf) return -1;
	bar_menu_close();
	S.mbuf = shm_buffer(w, h, &S.mdata, &S.msize);
	if (!S.mbuf) return -1;
	S.mw = w; S.mh = h;
	struct xdg_positioner *pos = xdg_wm_base_create_positioner(S.wm);
	xdg_positioner_set_size(pos, w, h);
	xdg_positioner_set_anchor_rect(pos, x, 0, 1, 1);
	xdg_positioner_set_anchor(pos, XDG_POSITIONER_ANCHOR_TOP_LEFT);
	xdg_positioner_set_gravity(pos, XDG_POSITIONER_GRAVITY_TOP_RIGHT);
	xdg_positioner_set_constraint_adjustment(pos, XDG_POSITIONER_CONSTRAINT_ADJUSTMENT_SLIDE_X);
	S.msurf = wl_compositor_create_surface(S.comp);
	S.mxs = xdg_wm_base_get_xdg_surface(S.wm, S.msurf);
	xdg_surface_add_listener(S.mxs, &mxs_listener, NULL);
	S.mpop = xdg_surface_get_popup(S.mxs, NULL, pos);
	xdg_popup_add_listener(S.mpop, &mp_listener, NULL);
	zwlr_layer_surface_v1_get_popup(S.lsurf, S.mpop);
	xdg_popup_grab(S.mpop, S.seat, S.serial);
	wl_surface_commit(S.msurf);
	xdg_positioner_destroy(pos);
	wl_display_flush(S.dpy);
	return 0;
}

void bar_menu_commit(void) {
	if (!S.mbuf || !S.msurf) return;
	wl_surface_attach(S.msurf, S.mbuf, 0, 0);
	wl_surface_damage_buffer(S.msurf, 0, 0, S.mw, S.mh);
	wl_surface_commit(S.msurf);
	wl_display_flush(S.dpy);
}

uint8_t *bar_menu_data(void) { return S.mdata; }
int bar_menu_width(void) { return S.mw; }
int bar_menu_height(void) { return S.mh; }

/* registry */
static void reg_global(void *d, struct wl_registry *r, uint32_t name, const char *iface, uint32_t ver) {
	if (!strcmp(iface, wl_compositor_interface.name))
		S.comp = wl_registry_bind(r, name, &wl_compositor_interface, ver < 4 ? ver : 4);
	else if (!strcmp(iface, wl_shm_interface.name))
		S.shm = wl_registry_bind(r, name, &wl_shm_interface, 1);
	else if (!strcmp(iface, wl_seat_interface.name) && !S.seat) {
		S.seat = wl_registry_bind(r, name, &wl_seat_interface, ver < 5 ? ver : 5);
		wl_seat_add_listener(S.seat, &seat_listener, NULL);
	} else if (!strcmp(iface, xdg_wm_base_interface.name))
		S.wm = wl_registry_bind(r, name, &xdg_wm_base_interface, 1);
	else if (!strcmp(iface, zwlr_layer_shell_v1_interface.name))
		S.ls = wl_registry_bind(r, name, &zwlr_layer_shell_v1_interface, ver < 4 ? ver : 4);
	else if (!strcmp(iface, zwlr_foreign_toplevel_manager_v1_interface.name)) {
		S.ftm = wl_registry_bind(r, name, &zwlr_foreign_toplevel_manager_v1_interface, ver < 3 ? ver : 3);
		zwlr_foreign_toplevel_manager_v1_add_listener(S.ftm, &ftm_listener, NULL);
	}
}
static void reg_remove(void *d, struct wl_registry *r, uint32_t name) {
	/* names are not tracked per-interface; losing a required global is fatal for a bar */
	fprintf(stderr, "bar: global %u removed\n", name);
}
static const struct wl_registry_listener reg_listener = { reg_global, reg_remove };

int bar_connect(void) {
	S.dpy = wl_display_connect(NULL);
	if (!S.dpy) return -1;
	S.reg = wl_display_get_registry(S.dpy);
	wl_registry_add_listener(S.reg, &reg_listener, NULL);
	wl_display_roundtrip(S.dpy);
	wl_display_roundtrip(S.dpy);
	if (!S.comp || !S.shm || !S.ls) return -2;
	if (S.wm) xdg_wm_base_add_listener(S.wm, &wm_listener, NULL);
	return 0;
}

int bar_create(int height) {
	S.height = height;
	S.surf = wl_compositor_create_surface(S.comp);
	S.lsurf = zwlr_layer_shell_v1_get_layer_surface(S.ls, S.surf, NULL, ZWLR_LAYER_SHELL_V1_LAYER_BOTTOM, "wltrbar");
	zwlr_layer_surface_v1_add_listener(S.lsurf, &ls_listener, NULL);
	zwlr_layer_surface_v1_set_anchor(S.lsurf,
		ZWLR_LAYER_SURFACE_V1_ANCHOR_BOTTOM | ZWLR_LAYER_SURFACE_V1_ANCHOR_LEFT | ZWLR_LAYER_SURFACE_V1_ANCHOR_RIGHT);
	zwlr_layer_surface_v1_set_size(S.lsurf, 0, height);
	zwlr_layer_surface_v1_set_exclusive_zone(S.lsurf, height);
	wl_surface_commit(S.surf);
	return wl_display_roundtrip(S.dpy);
}

void bar_commit(void) {
	if (!S.buf) return;
	wl_surface_attach(S.surf, S.buf, 0, 0);
	wl_surface_damage_buffer(S.surf, 0, 0, S.w, S.h);
	wl_surface_commit(S.surf);
	wl_display_flush(S.dpy);
}

void bar_activate(uint32_t id) {
	for (struct toplevel *t = S.tops; t; t = t->next)
		if (t->id == id && S.seat) { zwlr_foreign_toplevel_handle_v1_activate(t->h, S.seat); wl_display_flush(S.dpy); return; }
}

void bar_toplevel_action(uint32_t id, int action) {
	for (struct toplevel *t = S.tops; t; t = t->next) {
		if (t->id != id) continue;
		if (action == 0) zwlr_foreign_toplevel_handle_v1_set_minimized(t->h);
		else if (action == 1) zwlr_foreign_toplevel_handle_v1_unset_minimized(t->h);
		else if (action == 2) zwlr_foreign_toplevel_handle_v1_close(t->h);
		wl_display_flush(S.dpy);
		return;
	}
}

int bar_fd(void) { return wl_display_get_fd(S.dpy); }
int bar_flush(void) { return wl_display_flush(S.dpy); }
int bar_dispatch_pending(void) { return wl_display_dispatch_pending(S.dpy); }
int bar_prepare_read(void) { return wl_display_prepare_read(S.dpy); }
int bar_read_events(void) { return wl_display_read_events(S.dpy); }
void bar_cancel_read(void) { wl_display_cancel_read(S.dpy); }
int bar_dispatch(void) { return wl_display_dispatch(S.dpy); }
uint8_t *bar_data(void) { return S.data; }
int bar_width(void) { return S.w; }
int bar_height(void) { return S.h; }
int bar_stride(void) { return S.w * 4; }

void bar_disconnect(void) {
	bar_menu_close();
	destroy_buffer();
	if (S.lsurf) zwlr_layer_surface_v1_destroy(S.lsurf);
	if (S.surf) wl_surface_destroy(S.surf);
	if (S.dpy) wl_display_disconnect(S.dpy);
	memset(&S, 0, sizeof S);
}
