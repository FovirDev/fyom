# 静态资源服务规则

本文档定义了 fyom 内嵌前端包在生产环境中的静态资源服务契约。
所有规则均适用于 `internal/server/server.go` 中的
`staticFileHandler` 和 `web.Dist` embed.FS。

## 规则

1. **绝不要对 embed FS 使用 `http.ServeFile`。**
   `http.ServeFile` 使用 `os.Open`，而它并不了解 `embed.FS`。
   请改用 `fs.ReadFile(fsys, path)` + `w.Write(data)`。

2. **MIME 类型由原始的逻辑文件名确定。**
   在提供 `assets/app.js.br` 时，Content-Type 必须是
   `text/javascript; charset=utf-8`，而**不是** `application/brotli`。
   `.br` / `.gz` 后缀表示的是压缩方式，而不是文件类型。

3. **压缩路径与逻辑请求路径的语义是分开的。**
   请求 `/assets/app.js` 并带上 `Accept-Encoding: br` 时，返回的是
   `dist/assets/app.js.br`，并带有 `Content-Encoding: br`，但 MIME 类型和
   缓存控制头仍根据 `assets/app.js` 确定。

4. **缺失的 `/assets/...` 文件必须返回 404，而不是回退到 SPA。**
   `/assets/does-not-exist.js` 返回 404，并带有 `Cache-Control: no-store`。
   只有非资源路由（例如 `/library/123`）才会回退到 `index.html`。

5. **`index.html` 必须是 `Cache-Control: no-cache`。**
   绝不能让 SPA 入口页被长时间缓存。

6. **带哈希的资源必须是 `Cache-Control: public, max-age=31536000, immutable`。**
   `/assets/` 下任何文件名中带有内容哈希片段的文件
   （例如 `index-abc123.js`）都会得到不可变的缓存。

7. **缺失的静态文件必须是 `Cache-Control: no-store`。**
   静态资源的 404 响应包含 `Cache-Control: no-store`。

8. **`HEAD` 在响应头方面必须与 `GET` 行为一致，但没有响应体。**
   `HEAD /assets/app.js` 返回与 `GET /assets/app.js` 相同的状态、Content-Type 和
   Cache-Control，但响应体为空。

## 文件布局

内嵌 FS 的根目录是 `frontend/dist/`（通过 `//go:embed dist`）。

| 逻辑请求         | FS 路径         |
|-----------------|---------------|
| `/`             | `dist/index.html` |
| `/assets/foo.js`| `dist/assets/foo.js` |
| `/favicon.ico`  | `dist/favicon.ico` |

## 压缩选择顺序

1. 如果 `Accept-Encoding` 包含 `br` 且 `<file>.br` 存在 → 提供 brotli
2. 否则，如果 `Accept-Encoding` 包含 `gzip` 且 `<file>.gz` 存在 → 提供 gzip
3. 否则 → 提供未压缩的原始文件
