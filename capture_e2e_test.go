package pageshot

import (
	"bytes"
	"context"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestCaptureFirstScreenE2E(t *testing.T) {
	if os.Getenv("SCREENSHOT_E2E") != "1" {
		t.Skip("set SCREENSHOT_E2E=1 to use the local browser")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><body><h1>Asset Map</h1></body></html>"))
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	image, err := Capture(ctx, server.URL, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(image.Data) == 0 || image.Width != defaultViewportWidth || image.Height != defaultViewportHeight {
		t.Fatalf("unexpected screenshot: bytes=%d size=%dx%d", len(image.Data), image.Width, image.Height)
	}
}

func TestCaptureFullPageE2E(t *testing.T) {
	if os.Getenv("SCREENSHOT_E2E") != "1" {
		t.Skip("set SCREENSHOT_E2E=1 to use the local browser")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/long":
			_, _ = w.Write([]byte(`<html><body style="margin:0"><div style="height:3000px;background:linear-gradient(#ffffff,#00ff00)"></div></body></html>`))
		case "/huge":
			_, _ = w.Write([]byte(`<html><body style="margin:0"><div style="height:20000px;background:#ffffff"></div></body></html>`))
		case "/delayed":
			_, _ = w.Write([]byte(`<html><body style="margin:0"><script>setTimeout(function(){var d=document.createElement('div');d.style.cssText='position:absolute;top:100px;left:100px;width:1000px;height:600px;background:#ff0000';document.body.appendChild(d);},400);</script></body></html>`))
		default:
			_, _ = w.Write([]byte(`<html><body style="margin:0"><div style="height:800px;background:#ffffff"></div></body></html>`))
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	capture := func(path string, opts Options) Image {
		t.Helper()
		started := time.Now()
		image, err := Capture(ctx, server.URL+path, opts)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("path=%s fullPage=%v delay=%v size=%dx%d bytes=%d elapsed=%v", path, opts.FullPage, opts.RenderDelay, image.Width, image.Height, len(image.Data), time.Since(started))
		return image
	}

	longImage := capture("/long", Options{FullPage: true})
	if longImage.Width != defaultViewportWidth || longImage.Height != 3000 {
		t.Fatalf("full page = %dx%d, want %dx%d", longImage.Width, longImage.Height, defaultViewportWidth, 3000)
	}

	hugeImage := capture("/huge", Options{FullPage: true})
	if hugeImage.Height != defaultMaxFullPage {
		t.Fatalf("huge page height = %d, want %d", hugeImage.Height, defaultMaxFullPage)
	}

	plainImage := capture("/delayed", Options{})
	fullImage := capture("/delayed", Options{FullPage: true, RenderDelay: time.Second})
	if nonWhitePixels(plainImage.Data) >= nonWhitePixels(fullImage.Data) {
		t.Fatal("render delay did not capture the late content")
	}
	if fullImage.Height != defaultViewportHeight {
		t.Fatalf("delayed page height = %d, want %d", fullImage.Height, defaultViewportHeight)
	}

	// RenderDelay 在首屏模式下同样生效：不等待时抓到空白，等待后抓到内容。
	delayedImage := capture("/delayed", Options{RenderDelay: time.Second})
	if nonWhitePixels(plainImage.Data) >= nonWhitePixels(delayedImage.Data) {
		t.Fatal("first screen render delay did not capture the late content")
	}
}

// nonWhitePixels 统计采样点里非白色的数量，用于比较页面内容是否渲染。
func nonWhitePixels(data []byte) uint64 {
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return 0
	}
	var count uint64
	for y := 100; y < 700; y += 20 {
		for x := 100; x < 1100; x += 20 {
			r, g, b, _ := img.At(x, y).RGBA()
			if r>>8 < 240 || g>>8 < 240 || b>>8 < 240 {
				count++
			}
		}
	}
	return count
}
