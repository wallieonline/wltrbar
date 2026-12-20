// Package icons resolves application icons (PNG and SVG) from .desktop files and icon themes.
package icons

/*
#cgo pkg-config: cairo librsvg-2.0
#include <stdlib.h>
#include <cairo.h>

unsigned char* render_svg(const char* filename, int size, int* out_width, int* out_height);
void free_svg_buffer(unsigned char* buf);
void copy_buffer(void* dst, void* src, int size);
*/
import "C"
import (
	"bufio"
	"image"
	_ "image/png"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unsafe"
)

// Icon holds premultiplied native-endian ARGB32 pixels as expected by Cairo.
type Icon struct {
	Data []byte
	W, H int
}

type candidate struct {
	size  int
	path  string
	isSVG bool
}

type theme struct {
	name     string
	inherits []string
	dirs     []string
}

var (
	once    sync.Once
	index   map[string][]candidate
	desktop map[string]string // lowercase app id / wm class / exec basename -> icon name
	themes  map[string]*theme // theme name -> theme info
	cache   sync.Map
	sizeRe  = regexp.MustCompile(`^(\d+)(x\d+)?(@\d+x?)?$`)
)

func dataDirs() []string {
	dirs := []string{}
	if h := os.Getenv("XDG_DATA_HOME"); h != "" {
		dirs = append(dirs, h)
	} else if h, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(h, ".local/share"))
	}
	if h, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(h, ".local/share/flatpak/exports/share"))
		dirs = append(dirs, "/var/lib/flatpak/exports/share")
	}
	xdg := os.Getenv("XDG_DATA_DIRS")
	if xdg == "" {
		xdg = "/usr/local/share:/usr/share"
	}
	return append(dirs, strings.Split(xdg, ":")...)
}

func iconDirs() []string {
	dirs := dataDirs()
	iconDirs := []string{}
	for _, d := range dirs {
		iconDirs = append(iconDirs, filepath.Join(d, "icons"))
	}
	if h, err := os.UserHomeDir(); err == nil {
		iconDirs = append(iconDirs, filepath.Join(h, ".icons"))
	}
	return iconDirs
}

func build() {
	index = map[string][]candidate{}
	desktop = map[string]string{}
	themes = map[string]*theme{}
	for _, d := range dataDirs() {
		scanApplications(filepath.Join(d, "applications"))
		scanPixmaps(filepath.Join(d, "pixmaps"))
	}
	for _, d := range iconDirs() {
		scanIcons(d)
		scanThemes(d)
	}
}

func scanApplications(dir string) {
	filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(strings.ToLower(p), ".desktop") {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		var icon, wmClass, exec string
		inEntry := false
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			l := sc.Text()
			if strings.HasPrefix(l, "[") {
				inEntry = strings.ToLower(l) == "[desktop entry]"
				continue
			}
			if !inEntry {
				continue
			}
			l = strings.TrimSpace(l)
			switch {
			case strings.HasPrefix(strings.ToLower(l), "icon="):
				icon = strings.TrimSpace(strings.TrimPrefix(l, "Icon="))
			case strings.HasPrefix(strings.ToLower(l), "startupwmclass="):
				wmClass = strings.TrimSpace(strings.TrimPrefix(l, "StartupWMClass="))
			case strings.HasPrefix(strings.ToLower(l), "exec="):
				exec = strings.TrimSpace(strings.TrimPrefix(l, "Exec="))
			}
		}
		if icon == "" {
			return nil
		}
		base := strings.ToLower(strings.TrimSuffix(filepath.Base(p), ".desktop"))
		for _, k := range []string{base, strings.ToLower(wmClass)} {
			if k != "" {
				if _, ok := desktop[k]; !ok {
					desktop[k] = strings.ToLower(icon)
				}
			}
		}
		if f := strings.Fields(exec); len(f) > 0 {
			k := strings.ToLower(filepath.Base(f[0]))
			if _, ok := desktop[k]; !ok {
				desktop[k] = strings.ToLower(icon)
			}
		}
		return nil
	})
}

func scanIcons(dir string) {
	filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(p), ".png") && !strings.HasSuffix(strings.ToLower(p), ".svg") {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		parts := strings.Split(rel, string(filepath.Separator))
		size := 0
		isSVG := strings.HasSuffix(strings.ToLower(p), ".svg")
		isScalable := false

		for _, part := range parts[1 : len(parts)-1] {
			if m := sizeRe.FindStringSubmatch(part); m != nil {
				size, _ = strconv.Atoi(m[1])
			}
			if part == "scalable" {
				isScalable = true
				size = 1000
			}
		}

		if size == 0 && !isScalable {
			return nil
		}

		name := strings.ToLower(strings.TrimSuffix(parts[len(parts)-1], filepath.Ext(parts[len(parts)-1])))
		index[name] = append(index[name], candidate{size, p, isSVG})
		return nil
	})
}

func scanPixmaps(dir string) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		name := strings.ToLower(e.Name())
		if strings.HasSuffix(name, ".png") {
			base := strings.TrimSuffix(name, ".png")
			index[base] = append(index[base], candidate{1000, filepath.Join(dir, e.Name()), false})
		} else if strings.HasSuffix(name, ".svg") {
			base := strings.TrimSuffix(name, ".svg")
			index[base] = append(index[base], candidate{1000, filepath.Join(dir, e.Name()), true})
		}
	}
}

func scanThemes(dir string) {
	indexFile := filepath.Join(dir, "index.theme")
	f, err := os.Open(indexFile)
	if err != nil {
		return
	}
	defer f.Close()

	var name, inherits string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(l, "[") {
			continue
		}
		if strings.HasPrefix(l, "Name=") {
			name = strings.TrimSpace(strings.TrimPrefix(l, "Name="))
		} else if strings.HasPrefix(l, "Inherits=") {
			inherits = strings.TrimSpace(strings.TrimPrefix(l, "Inherits="))
		}
	}

	if name == "" {
		return
	}

	ents, _ := os.ReadDir(dir)
	var themeDirs []string
	for _, e := range ents {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			themeDirs = append(themeDirs, filepath.Join(dir, e.Name()))
		}
	}

	var inheritList []string
	if inherits != "" {
		inheritList = strings.Split(inherits, ",")
		for i := range inheritList {
			inheritList[i] = strings.TrimSpace(inheritList[i])
		}
	}

	themes[name] = &theme{
		name:     name,
		inherits: inheritList,
		dirs:     themeDirs,
	}
}

func ForApp(appID string, size int) *Icon {
	if appID == "" {
		return nil
	}
	once.Do(build)

	if name, ok := desktop[strings.ToLower(appID)]; ok {
		if ic := ByName(name, size); ic != nil {
			return ic
		}
	}

	if ic := ByName(appID, size); ic != nil {
		return ic
	}
	if ic := ByName(strings.ToLower(appID), size); ic != nil {
		return ic
	}

	// Fallback: strip reverse-DNS prefix (e.g., org.gnome.Nautilus -> Nautilus)
	if parts := strings.Split(appID, "."); len(parts) > 1 {
		base := parts[len(parts)-1]
		if ic := ByName(base, size); ic != nil {
			return ic
		}
		if ic := ByName(strings.ToLower(base), size); ic != nil {
			return ic
		}
	}

	// Fallback: strip version suffix (e.g., gimp-2.10 -> gimp)
	if idx := strings.LastIndex(appID, "-"); idx > 0 {
		base := appID[:idx]
		if ic := ByName(base, size); ic != nil {
			return ic
		}
		if ic := ByName(strings.ToLower(base), size); ic != nil {
			return ic
		}
	}

	// Fallback: try generic application icon
	for _, fallbackName := range []string{"application-x-executable", "unknown", "application-default-icon"} {
		if ic := ByName(fallbackName, size); ic != nil {
			return ic
		}
	}

	return nil
}

func ByName(name string, size int) *Icon {
	if name == "" {
		return nil
	}
	name = strings.ToLower(name)
	key := name + "@" + strconv.Itoa(size)
	if v, ok := cache.Load(key); ok {
		ic, _ := v.(*Icon)
		return ic
	}
	var ic *Icon
	if filepath.IsAbs(name) {
		ic = loadFile(name, size)
	} else {
		once.Do(build)
		best := -1
		cs := index[name]
		for i, c := range cs {
			if best < 0 || better(c.size, cs[best].size, size) {
				best = i
			}
		}
		if best >= 0 {
			ic = loadFile(cs[best].path, size)
		}
	}
	cache.Store(key, ic)
	return ic
}

func better(a, b, want int) bool {
	switch {
	case a >= want && b < want:
		return true
	case a < want && b >= want:
		return false
	case a >= want:
		return a < b
	}
	return a > b
}

func loadFile(path string, targetSize int) *Icon {
	isSVG := strings.HasSuffix(strings.ToLower(path), ".svg")
	if isSVG {
		return loadSVG(path, targetSize)
	}
	return loadPNG(path, targetSize)
}

func loadSVG(path string, size int) *Icon {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	var w, h C.int
	data := C.render_svg(cPath, C.int(size), &w, &h)
	if data == nil {
		return nil
	}
	defer C.free_svg_buffer(data)

	width := int(w)
	height := int(h)
	bytes := width * height * 4

	out := make([]byte, bytes)
	C.copy_buffer(unsafe.Pointer(&out[0]), unsafe.Pointer(data), C.int(bytes))

	return &Icon{out, width, height}
}

func loadPNG(path string, targetSize int) *Icon {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()

	if w > targetSize || h > targetSize {
		return scalePNG(img, w, h, targetSize)
	}

	out := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			o := (y*w + x) * 4
			out[o], out[o+1], out[o+2], out[o+3] = byte(bl>>8), byte(g>>8), byte(r>>8), byte(a>>8)
		}
	}
	return &Icon{out, w, h}
}

func scalePNG(img image.Image, w, h, targetSize int) *Icon {
	srcSurface := C.cairo_image_surface_create(C.CAIRO_FORMAT_ARGB32, C.int(w), C.int(h))
	if C.cairo_surface_status(srcSurface) != C.CAIRO_STATUS_SUCCESS {
		return nil
	}
	defer C.cairo_surface_destroy(srcSurface)

	srcData := C.cairo_image_surface_get_data(srcSurface)

	goData := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			o := (y*w + x) * 4
			// Cairo expects ARGB32 in native byte order
			goData[o] = byte(bl >> 8)
			goData[o+1] = byte(g >> 8)
			goData[o+2] = byte(r >> 8)
			goData[o+3] = byte(a >> 8)
		}
	}
	C.copy_buffer(unsafe.Pointer(srcData), unsafe.Pointer(&goData[0]), C.int(w*h*4))
	C.cairo_surface_mark_dirty(srcSurface)

	dstSurface := C.cairo_image_surface_create(C.CAIRO_FORMAT_ARGB32, C.int(targetSize), C.int(targetSize))
	if C.cairo_surface_status(dstSurface) != C.CAIRO_STATUS_SUCCESS {
		return nil
	}
	defer C.cairo_surface_destroy(dstSurface)

	cr := C.cairo_create(dstSurface)
	defer C.cairo_destroy(cr)

	C.cairo_set_antialias(cr, C.CAIRO_ANTIALIAS_BEST)
	C.cairo_set_operator(cr, C.CAIRO_OPERATOR_SOURCE)

	scale := float64(targetSize) / float64(w)
	C.cairo_scale(cr, C.double(scale), C.double(scale))
	C.cairo_set_source_surface(cr, srcSurface, 0, 0)
	C.cairo_paint(cr)

	C.cairo_surface_flush(dstSurface)

	dstData := C.cairo_image_surface_get_data(dstSurface)
	bytes := targetSize * targetSize * 4

	out := make([]byte, bytes)
	C.copy_buffer(unsafe.Pointer(&out[0]), unsafe.Pointer(dstData), C.int(bytes))

	return &Icon{out, targetSize, targetSize}
}
