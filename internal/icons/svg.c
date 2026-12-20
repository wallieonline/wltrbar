#include <stdlib.h>
#include <string.h>
#include <librsvg-2.0/librsvg/rsvg.h>

// Render an SVG file to ARGB32 pixels at the given size.
// Returns NULL on error. Caller must free() the returned buffer.
unsigned char* render_svg(const char* filename, int size, int* out_width, int* out_height) {
	GError* error = NULL;
	RsvgHandle* handle = rsvg_handle_new_from_file(filename, &error);
	if (error || !handle) {
		if (error) g_error_free(error);
		return NULL;
	}

	gboolean has_width, has_height;
	RsvgLength width, height;
	rsvg_handle_get_intrinsic_dimensions(handle, &has_width, &width, &has_height, &height, NULL, NULL);

	double svg_width = has_width ? width.length : 100.0;
	double svg_height = has_height ? height.length : 100.0;

	if (svg_width <= 0 || svg_height <= 0) {
		g_object_unref(handle);
		return NULL;
	}

	*out_width = size;
	*out_height = size;

	cairo_surface_t* surface = cairo_image_surface_create(CAIRO_FORMAT_ARGB32, size, size);
	if (cairo_surface_status(surface) != CAIRO_STATUS_SUCCESS) {
		g_object_unref(handle);
		return NULL;
	}

	cairo_t* cr = cairo_create(surface);
	if (cairo_status(cr) != CAIRO_STATUS_SUCCESS) {
		cairo_surface_destroy(surface);
		g_object_unref(handle);
		return NULL;
	}

	double scale = (double)size / svg_width;
	cairo_scale(cr, scale, scale);

	RsvgRectangle viewport = {0, 0, svg_width, svg_height};
	if (!rsvg_handle_render_document(handle, cr, &viewport, &error)) {
		cairo_destroy(cr);
		cairo_surface_destroy(surface);
		g_object_unref(handle);
		if (error) g_error_free(error);
		return NULL;
	}

	cairo_surface_flush(surface);
	unsigned char* data = cairo_image_surface_get_data(surface);
	int stride = cairo_image_surface_get_stride(surface);
	int size_bytes = stride * size;

	unsigned char* result = malloc(size_bytes);
	if (result) {
		memcpy(result, data, size_bytes);
	}

	cairo_destroy(cr);
	cairo_surface_destroy(surface);
	g_object_unref(handle);

	return result;
}

void free_svg_buffer(unsigned char* buf) {
	if (buf) free(buf);
}

void copy_buffer(void* dst, void* src, int size) {
	memcpy(dst, src, size);
}
