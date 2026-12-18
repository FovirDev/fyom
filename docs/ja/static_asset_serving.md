# 静的アセットの配信ルール

このドキュメントは、fyom の組み込みフロントエンドバンドルに対する
本番環境の静的アセット配信契約を定義します。すべてのルールは、
`internal/server/server.go` の `staticFileHandler` と `web.Dist` embed.FS に
適用されます。

## ルール

1. **embed FS に対して `http.ServeFile` を使用してはいけません。**
   `http.ServeFile` は `os.Open` を使用しますが、これは `embed.FS` を
   認識しません。代わりに `fs.ReadFile(fsys, path)` + `w.Write(data)` を使用してください。

2. **MIME タイプは、元の論理ファイル名から決定されます。**
   `assets/app.js.br` を配信する場合、Content-Type は `text/javascript; charset=utf-8` で
   なければならず、`application/brotli` ではありません。
   `.br` / `.gz` サフィックスは圧縮を示すものであり、ファイル種別ではありません。

3. **圧縮パスは、論理的なリクエストパスの意味論とは別のものです。**
   `Accept-Encoding: br` を付けて `/assets/app.js` をリクエストすると、
   `Content-Encoding: br` を付けて `dist/assets/app.js.br` が配信されますが、MIME と
   キャッシュ制御は `assets/app.js` から導出されます。

4. **存在しない `/assets/...` ファイルは、SPA フォールバックではなく 404 を返さなければなりません。**
   `/assets/does-not-exist.js` は `Cache-Control: no-store` を付けて 404 を返します。
   アセット以外のルート（例： `/library/123`）のみが `index.html` にフォールバックします。

5. **`index.html` は `Cache-Control: no-cache` でなければなりません。**
   SPA のエントリポイントは、決して積極的にキャッシュされてはなりません。

6. **ハッシュ付きアセットは `Cache-Control: public, max-age=31536000, immutable` でなければなりません。**
   `/assets/` 配下で、ファイル名にコンテンツハッシュのセグメントを
   含むファイル（例： `index-abc123.js`）は、不変のキャッシュを取得します。

7. **存在しない静的ファイルは `Cache-Control: no-store` でなければなりません。**
   静的アセットの 404 レスポンスには `Cache-Control: no-store` が含まれます。

8. **`HEAD` は、ヘッダーに関しては `GET` と同じように動作しなければなりませんが、レスポンスボディはありません。**
   `HEAD /assets/app.js` は `GET /assets/app.js` と同じステータス、Content-Type、
   Cache-Control を返しますが、ボディは空です。

## ファイル構成

組み込み FS のルートは `frontend/dist/` です（`//go:embed dist` による）。

| 論理リクエスト   | FS パス         |
|-----------------|---------------|
| `/`             | `dist/index.html` |
| `/assets/foo.js`| `dist/assets/foo.js` |
| `/favicon.ico`  | `dist/favicon.ico` |

## 圧縮の選択順序

1. `Accept-Encoding` に `br` が含まれ、`<file>.br` が存在する場合 → brotli を配信
2. そうでなければ、`Accept-Encoding` に `gzip` が含まれ、`<file>.gz` が存在する場合 → gzip を配信
3. そうでなければ → 圧縮されていない元のファイルを配信
