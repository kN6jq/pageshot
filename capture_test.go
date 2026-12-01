package pageshot

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestChromeExecutableFromEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chrome.exe")
	if err := os.WriteFile(path, []byte("binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHROME_PATH", path)
	if got := chromeExecutable(); got != path {
		t.Fatalf("chromeExecutable() = %q, want %q", got, path)
	}
	t.Setenv("CHROME_PATH", filepath.Join(t.TempDir(), "missing.exe"))
	if got := chromeExecutable(); got != "" {
		t.Fatalf("chromeExecutable() = %q, want empty", got)
	}
}

func TestShrinkJPEG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, defaultViewportWidth, defaultViewportHeight))
	source := rand.New(rand.NewSource(42))
	for i := 0; i < defaultViewportWidth*defaultViewportHeight; i++ {
		img.SetRGBA(i%defaultViewportWidth, i/defaultViewportWidth, color.RGBA{
			R: uint8(source.Intn(256)), G: uint8(source.Intn(256)), B: uint8(source.Intn(256)), A: 255,
		})
	}
	var original bytes.Buffer
	if err := jpeg.Encode(&original, img, &jpeg.Options{Quality: defaultJPEGQuality}); err != nil {
		t.Fatal(err)
	}
	if original.Len() <= maxImageBytes {
		t.Fatalf("test image too small: %d bytes", original.Len())
	}
	shrunk := shrinkJPEG(original.Bytes())
	if len(shrunk) >= original.Len() {
		t.Fatalf("shrunk = %d bytes, original = %d bytes", len(shrunk), original.Len())
	}
	if _, err := jpeg.Decode(bytes.NewReader(shrunk)); err != nil {
		t.Fatalf("shrunk image is not JPEG: %v", err)
	}
}

func TestClampFullPageHeight(t *testing.T) {
	cases := []struct {
		name string
		in   float64
		max  int
		want float64
	}{
		{name: "zero", in: 0, max: 8000, want: defaultViewportHeight},
		{name: "short", in: 800, max: 8000, want: defaultViewportHeight},
		{name: "limit", in: 8000, max: 8000, want: 8000},
		{name: "too long", in: 20000, max: 8000, want: 8000},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			if got := clampFullPageHeight(item.in, item.max, defaultViewportHeight); got != item.want {
				t.Fatalf("clampFullPageHeight(%v) = %v, want %v", item.in, got, item.want)
			}
		})
	}
}

func TestResolveDefaults(t *testing.T) {
	opts := resolve(Options{})
	if opts.ViewportWidth != 1280 || opts.ViewportHeight != 800 {
		t.Fatalf("viewport = %dx%d, want 1280x800", opts.ViewportWidth, opts.ViewportHeight)
	}
	if opts.RenderDelay != 0 || opts.MaxFullPageHeight != 8000 || opts.JPEGQuality != 70 {
		t.Fatalf("defaults not applied: %+v", opts)
	}
	custom := resolve(Options{ViewportWidth: 1920, FullPage: true})
	if custom.ViewportWidth != 1920 || !custom.FullPage {
		t.Fatalf("custom options overwritten: %+v", custom)
	}
	delay := resolve(Options{RenderDelay: 2 * time.Second})
	if delay.RenderDelay != 2*time.Second {
		t.Fatalf("RenderDelay = %v, want 2s", delay.RenderDelay)
	}
}
