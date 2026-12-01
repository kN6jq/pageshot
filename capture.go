// Package pageshot 用复用的 Chrome/Edge 无头浏览器截取网页 JPEG，
// 支持首屏与全页两种模式，返回图片字节与解码后的真实像素尺寸。
package pageshot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

const (
	defaultViewportWidth  = 1280
	defaultViewportHeight = 800
	defaultJPEGQuality    = 70
	defaultRenderDelay    = 1 * time.Second
	defaultMaxFullPage    = 8000

	jpegQualityLow = 45
	maxImageBytes  = 500 * 1024
)

// ErrChromeUnavailable 表示本机找不到或启动不了 Chrome/Edge。
var ErrChromeUnavailable = errors.New("chrome unavailable")

// Options 控制单页截图的渲染与压缩方式；零值字段使用默认值。
type Options struct {
	// ViewportWidth/ViewportHeight 是模拟视口大小，默认 1280×800。
	ViewportWidth  int
	ViewportHeight int

	// FullPage 为 true 时截取整页：等待 RenderDelay 后按文档实际高度裁剪，
	// 高度封顶 MaxFullPageHeight；false 只截首屏，不多等。
	FullPage bool

	// RenderDelay 是全页模式在 DOM 就绪后额外等待的时间，默认 1 秒。
	RenderDelay time.Duration

	// MaxFullPageHeight 是全页截图的最大高度（CSS 像素），默认 8000。
	MaxFullPageHeight int

	// JPEGQuality 是输出质量 0~100，默认 70。
	JPEGQuality int
}

// Image 是截图结果；Width/Height 为解码后的真实像素尺寸。
type Image struct {
	Data   []byte
	Width  int
	Height int
}

var (
	browserOnce sync.Once
	browserCtx  context.Context
	browserErr  error
)

// Ensure 预热共享浏览器实例；找不到或启动失败时返回 ErrChromeUnavailable。
// Capture 内部也会自动调用，只有想提前探测可用性时才需要显式调用。
func Ensure(ctx context.Context) error {
	browserOnce.Do(func() {
		executable := chromeExecutable()
		if executable == "" {
			browserErr = ErrChromeUnavailable
			return
		}
		opts := []chromedp.ExecAllocatorOption{
			chromedp.ExecPath(executable),
			chromedp.Flag("headless", "new"),
			chromedp.Flag("no-sandbox", true),
			chromedp.Flag("disable-gpu", true),
			chromedp.Flag("window-size", fmt.Sprintf("%d,%d", defaultViewportWidth, defaultViewportHeight)),
		}
		allocatorCtx, _ := chromedp.NewExecAllocator(context.Background(), opts...)
		allocated, _ := chromedp.NewContext(allocatorCtx)
		if err := chromedp.Run(allocated); err != nil {
			browserErr = ErrChromeUnavailable
			return
		}
		browserCtx = allocated
	})
	return browserErr
}

// ChromePath 返回本机 Chrome/Edge 可执行路径，未找到时返回空。
func ChromePath() string { return chromeExecutable() }

// Capture 截取 target 页面并返回 JPEG 图片；同一进程内复用浏览器实例。
// 渲染等待与全页裁剪都计入调用方 ctx 的超时预算。
func Capture(ctx context.Context, target string, opts Options) (Image, error) {
	opts = resolve(opts)
	if err := Ensure(ctx); err != nil {
		return Image{}, err
	}
	tabCtx, cancelTab := chromedp.NewContext(browserCtx)
	defer cancelTab()

	var image Image
	actions := []chromedp.Action{
		chromedp.EmulateViewport(int64(opts.ViewportWidth), int64(opts.ViewportHeight)),
		chromedp.Navigate(target),
		chromedp.WaitReady("body", chromedp.ByQuery),
	}
	var height float64
	if opts.FullPage {
		actions = append(actions, chromedp.Sleep(opts.RenderDelay))
		actions = append(actions, chromedp.Evaluate(
			fmt.Sprintf("Math.min(document.documentElement.scrollHeight, %d)", opts.MaxFullPageHeight), &height,
		))
	}
	actions = append(actions, chromedp.ActionFunc(func(ctx context.Context) error {
		params := page.CaptureScreenshot().
			WithFormat(page.CaptureScreenshotFormatJpeg).
			WithQuality(int64(opts.JPEGQuality))
		if opts.FullPage {
			params = params.WithClip(&page.Viewport{
				X: 0, Y: 0, Width: float64(opts.ViewportWidth), Height: clampFullPageHeight(height, opts.MaxFullPageHeight, opts.ViewportHeight), Scale: 1,
			}).WithCaptureBeyondViewport(true)
		}
		buf, err := params.Do(ctx)
		if err != nil {
			return err
		}
		buf = shrinkJPEG(buf)
		config, err := jpeg.DecodeConfig(bytes.NewReader(buf))
		if err != nil {
			return err
		}
		image = Image{Data: buf, Width: config.Width, Height: config.Height}
		return nil
	}))

	if err := chromedp.Run(tabCtx, actions...); err != nil {
		return Image{}, err
	}
	return image, nil
}

// resolve 用默认值补齐 Options 的零值字段。
func resolve(opts Options) Options {
	if opts.ViewportWidth <= 0 {
		opts.ViewportWidth = defaultViewportWidth
	}
	if opts.ViewportHeight <= 0 {
		opts.ViewportHeight = defaultViewportHeight
	}
	if opts.RenderDelay <= 0 {
		opts.RenderDelay = defaultRenderDelay
	}
	if opts.MaxFullPageHeight <= 0 {
		opts.MaxFullPageHeight = defaultMaxFullPage
	}
	if opts.JPEGQuality <= 0 {
		opts.JPEGQuality = defaultJPEGQuality
	}
	return opts
}

// clampFullPageHeight 把全页截图高度限制在视口高度与 max 之间。
func clampFullPageHeight(h float64, max, viewport int) float64 {
	if h < float64(viewport) {
		return float64(viewport)
	}
	if h > float64(max) {
		return float64(max)
	}
	return h
}

// shrinkJPEG 在截图超过 500KB 时以更低质量重编一次，仍超限则保留原图。
func shrinkJPEG(data []byte) []byte {
	if len(data) <= maxImageBytes {
		return data
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return data
	}
	var compressed bytes.Buffer
	if err := jpeg.Encode(&compressed, img, &jpeg.Options{Quality: jpegQualityLow}); err != nil {
		return data
	}
	if compressed.Len() >= len(data) {
		return data
	}
	return compressed.Bytes()
}

func chromeExecutable() string {
	for _, key := range []string{"CHROME_PATH", "CHROME_BIN"} {
		if path := strings.TrimSpace(os.Getenv(key)); path != "" {
			if info, err := os.Stat(path); err == nil && !info.IsDir() {
				return path
			}
			return ""
		}
	}
	for _, name := range []string{"chrome", "chrome.exe", "google-chrome", "chromium", "msedge", "msedge.exe"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	roots := []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")}
	relatives := []string{
		filepath.Join("Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join("Microsoft", "Edge", "Application", "msedge.exe"),
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		for _, relative := range relatives {
			path := filepath.Join(root, relative)
			if info, err := os.Stat(path); err == nil && !info.IsDir() {
				return path
			}
		}
	}
	return ""
}
