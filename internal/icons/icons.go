// Package icons resolves application icons (PNG only) from .desktop files and icon themes.
package icons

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
)

// Icon holds premultiplied native-endian ARGB32 pixels as expected by Cairo.
type Icon struct {
	Data []byte
	W, H int
}

type candidate struct {
	size int
	path string
}

var (
	once    sync.Once
	index   map[string][]candidate
	desktop map[string]string // lowercase app id / wm class / exec basename -> icon name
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
	xdg := os.Getenv("XDG_DATA_DIRS")
	if xdg == "" {
		xdg = "/usr/local/share:/usr/share"
	}
	return append(dirs, strings.Split(xdg, ":")...)
}

func build() {
	index = map[string][]candidate{}
	desktop = map[string]string{}
	for _, d := range dataDirs() {
		scanApplications(filepath.Join(d, "applications"))
		scanIcons(filepath.Join(d, "icons"))
		scanPixmaps(filepath.Join(d, "pixmaps"))
	}
}

func scanApplications(dir string) {
	filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(p, ".desktop") {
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
				inEntry = l == "[Desktop Entry]"
				continue
			}
			if !inEntry {
				continue
			}
			switch {
			case strings.HasPrefix(l, "Icon="):
				icon = strings.TrimPrefix(l, "Icon=")
			case strings.HasPrefix(l, "StartupWMClass="):
				wmClass = strings.TrimPrefix(l, "StartupWMClass=")
			case strings.HasPrefix(l, "Exec="):
				exec = strings.TrimPrefix(l, "Exec=")
			}
		}
		if icon == "" {
			return nil
		}
		base := strings.TrimSuffix(filepath.Base(p), ".desktop")
		for _, k := range []string{base, wmClass} {
			if k != "" {
				if _, ok := desktop[strings.ToLower(k)]; !ok {
					desktop[strings.ToLower(k)] = icon
				}
			}
		}
		if f := strings.Fields(exec); len(f) > 0 {
			k := strings.ToLower(filepath.Base(f[0]))
			if _, ok := desktop[k]; !ok {
				desktop[k] = icon
			}
		}
		return nil
	})
}

func scanIcons(dir string) {
	filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(p, ".png") {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		parts := strings.Split(rel, string(filepath.Separator))
		size := 0
		for _, part := range parts[1 : len(parts)-1] {
			if m := sizeRe.FindStringSubmatch(part); m != nil {
				size, _ = strconv.Atoi(m[1])
			}
			if part == "symbolic" {
				return nil
			}
		}
		if size == 0 {
			return nil
		}
		name := strings.TrimSuffix(parts[len(parts)-1], ".png")
		index[name] = append(index[name], candidate{size, p})
		return nil
	})
}

func scanPixmaps(dir string) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".png") {
			name := strings.TrimSuffix(e.Name(), ".png")
			index[name] = append(index[name], candidate{1000, filepath.Join(dir, e.Name())})
		}
	}
}

// ForApp returns the icon for a Wayland app id.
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
	return ByName(strings.ToLower(appID), size)
}

// ByName returns the icon for a theme icon name or an absolute path.
func ByName(name string, size int) *Icon {
	if name == "" {
		return nil
	}
	key := name + "@" + strconv.Itoa(size)
	if v, ok := cache.Load(key); ok {
		ic, _ := v.(*Icon)
		return ic
	}
	var ic *Icon
	if filepath.IsAbs(name) {
		ic = load(name)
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
			ic = load(cs[best].path)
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

func load(path string) *Icon {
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
