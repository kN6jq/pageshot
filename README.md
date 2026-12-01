# pageshot

复用 Chrome/Edge 无头浏览器截取网页 JPEG 的 Go SDK，支持首屏与全页两种模式。

## 用法

```go
import "github.com/kN6jq/pageshot"

// 首屏 1280×800
image, err := pageshot.Capture(ctx, "https://example.com", pageshot.Options{})

// 全页：等待 1 秒渲染，按实际高度截取，8000px 封顶
image, err := pageshot.Capture(ctx, "https://example.com", pageshot.Options{FullPage: true})
// image.Data / image.Width / image.Height
```

## 行为约定

- 同一进程内复用一个浏览器实例；找不到或启动不了 Chrome/Edge 时返回 `ErrChromeUnavailable`。
- 浏览器探测顺序：`CHROME_PATH`/`CHROME_BIN` 环境变量 → PATH 里的 chrome/chromium/msedge → Windows 常见安装目录。
- `FullPage=false` 只截首屏，不多等；`FullPage=true` 在 DOM 就绪后等待 `RenderDelay`（默认 1 秒）再按文档实际高度裁剪，高度封顶 `MaxFullPageHeight`（默认 8000），且不低于视口高度。
- 渲染等待与截图计入调用方传入的 `ctx` 超时预算。
- 单图超过 500KB 自动以质量 45 重编一次，仍超限保留原图。
- 自定义视口：`Options{ViewportWidth: 1920, ViewportHeight: 1080}`；`JPEGQuality` 默认 70。

## 测试

```bash
go test ./...
SCREENSHOT_E2E=1 go test ./... -run E2E -v   # 需要本机 Chrome/Edge
```
