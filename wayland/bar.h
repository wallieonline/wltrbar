#ifndef BAR_H
#define BAR_H
#include <stdint.h>

#define MAX_OUTPUTS 16

enum toplevel_action {
	ACTION_MINIMIZE = 0,
	ACTION_UNMINIMIZE = 1,
	ACTION_CLOSE = 2
};

int  bar_connect(void);
void bar_disconnect(void);
int  bar_create(int height);
int  bar_create_for_output(int output_id, int height);
int  bar_num_outputs(void);
int  bar_fd(void);
int  bar_dispatch(void);
int  bar_flush(void);
int  bar_prepare_read(void);
int  bar_read_events(void);
void bar_cancel_read(void);
int  bar_dispatch_pending(void);
uint8_t *bar_data(int output_id);
int  bar_width(int output_id);
int  bar_height(int output_id);
int  bar_stride(int output_id);
void bar_commit(int output_id);
void bar_activate(uint32_t id);
void bar_toplevel_action(uint32_t id, int action);
int  bar_menu_open(int output_id, int x, int w, int h);
void bar_menu_close(void);
void bar_menu_commit(void);
uint8_t *bar_menu_data(void);
int  bar_menu_width(void);
int  bar_menu_height(void);
#endif
