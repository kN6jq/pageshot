# pageshot

复用 Chrome/Edge 无头浏览器截取网页 JPEG 的 Go SDK，支持首屏与全页两种模式。

## 用法

```go
import (
	"time"

	"github.com/kN6jq/pageshot"
)

// 首屏 1280×800，不等待
image, err := pageshot.Capture(ctx, "https://example.com", pageshot.Options{})

// 全页：按实际高度截取，8000px 封顶；渲染落定等待 1 秒
image, err := pageshot.Capture(ctx, "https://example.com", pageshot.Options{
	FullPage:    true,
	RenderDelay: time.Second,
})

// 首屏模式也支持渲染等待
image, err := pageshot.Capture(ctx, "https://example.com", pageshot.Options{
	RenderDelay: 2 * time.Second,
})
// image.Data / image.Width / image.Height
```

## 行为约定

- 同一进程内复用一个浏览器实例；找不到且自动下载失败时返回包裹 `ErrChromeUnavailable` 的错误。
- 浏览器获取顺序：`CHROME_PATH`/`CHROME_BIN` 环境变量 → PATH 里的 chrome/chromium/msedge → Windows 常见安装目录 → 自动下载 Chromium 到本地缓存（下载源依次尝试 Google、npmmirror、Playwright，国内网络可用）。
- `FullPage=false` 只截首屏；`FullPage=true` 按文档实际高度裁剪，高度封顶 `MaxFullPageHeight`（默认 8000），且不低于视口高度。
- `RenderDelay` 是 DOM 就绪后的额外等待时间，**独立于 FullPage**：大于 0 时任何模式都会等待，等于 0 表示不等待。例如 `Options{RenderDelay: 2 * time.Second}`。
- 渲染等待与截图计入调用方传入的 `ctx` 超时预算。
- 单图超过 500KB 自动以质量 45 重编一次，仍超限保留原图。
- 自定义视口：`Options{ViewportWidth: 1920, ViewportHeight: 1080}`；`JPEGQuality` 默认 70。

## 测试

```bash
go test ./...
SCREENSHOT_E2E=1 go test ./... -run E2E -v   # 需要本机 Chrome/Edge
```
