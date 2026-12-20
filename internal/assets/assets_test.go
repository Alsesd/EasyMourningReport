package assets

import (
	"image/png"
	"io/fs"
	"testing"
)

func TestEmbeddedTreeServesTheStaticFiles(t *testing.T) {
	for _, p := range []string{"static/sw.js", "static/manifest.webmanifest", "static/offline.html", "static/icon-dev.svg", "static/favicon.svg"} {
		if _, err := fs.Stat(FS(), p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}

func TestEmbeddedIconSizes(t *testing.T) {
	for _, test := range []struct {
		path string
		edge int
	}{
		{"static/icon-192.png", 192},
		{"static/icon-512.png", 512},
		{"static/apple-touch-icon.png", 180},
		{"static/badge-96.png", 96},
	} {
		t.Run(test.path, func(t *testing.T) {
			f, err := FS().Open(test.path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			icon, err := png.Decode(f)
			if err != nil {
				t.Fatal(err)
			}
			if got := icon.Bounds().Size(); got.X != test.edge || got.Y != test.edge {
				t.Fatalf("icon size = %v, want %d by %d", got, test.edge, test.edge)
			}
			// Maskable and iOS icons need an opaque background; Android notification badges are silhouettes.
			_, _, _, alpha := icon.At(0, 0).RGBA()
			if test.edge == 96 && alpha != 0 || test.edge != 96 && alpha != 0xffff {
				t.Errorf("unexpected corner alpha: %#x", alpha)
			}
		})
	}
}
