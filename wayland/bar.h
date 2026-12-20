#ifndef BAR_H
#define BAR_H
#include <stdint.h>

enum toplevel_action {
	ACTION_MINIMIZE = 0,
	ACTION_UNMINIMIZE = 1,
	ACTION_CLOSE = 2
};

int  bar_connect(void);
void bar_disconnect(void);
int  bar_create(int height);
int  bar_fd(void);
int  bar_dispatch(void);
int  bar_flush(void);
int  bar_prepare_read(void);
int  bar_read_events(void);
void bar_cancel_read(void);
int  bar_dispatch_pending(void);
uint8_t *bar_data(void);
int  bar_width(void);
int  bar_height(void);
int  bar_stride(void);
void bar_commit(void);
void bar_activate(uint32_t id);
void bar_toplevel_action(uint32_t id, int action);
int  bar_menu_open(int x, int w, int h);
void bar_menu_close(void);
void bar_menu_commit(void);
uint8_t *bar_menu_data(void);
int  bar_menu_width(void);
int  bar_menu_height(void);
#endif
