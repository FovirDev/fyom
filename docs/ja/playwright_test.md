# Playwright E2E テストガイド

## 概要

このドキュメントは、fyom フロントエンドの Playwright E2E テストの実行方法を
説明します。

テストファイルは `frontend/tests/` 配下にあります

## 前提条件

### バックエンドサーバーの起動（必須）
E2E テストを実行するには、ポート 27402 で fyom バックエンドサーバーが
起動している必要があります

```bash
# 1. Build the Go backend
cd fyom && CGO_ENABLED=0 go build -o /tmp/fyom-server ./cmd/fyom/

# 2. Start server with a temporary database
FYOM_AUTH_JWT_SECRET=***RE_SECRET=*** /tmp/fyom-server -db-path /tmp/fyom-e2e.db &
```

### 環境変数（必須）
```bash
export PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1
export PLAYWRIGHT_SKIP_VALIDATE_HOST_REQUIREMENTS=true
export NO_PROXY="localhost,127.0.0.1,::1"
export no_proxy="localhost,127.0.0.1,::1"
```

## Playwright テストの実行

### Taskfile を使用する（推奨）
```bash
cd fyom && nix develop --command bunx playwright test --config frontend/playwright.config.ts
```

### 直接コマンド
```bash
cd fyom/frontend
PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 \
PLAYWRIGHT_SKIP_VALIDATE_HOST_REQUIREMENTS=true \
NO_PROXY="localhost,127.0.0.1,::1" \
no_proxy="localhost,127.0.0.1,::1" \
npx playwright test --config playwright.config.ts
```

### よく使うテストコマンド
```bash
# Enter nix flake development environment
nix develop

# Go to web directory
cd web

# Run all E2E tests
bunx playwright test --config playwright.config.ts

# Run with headed browser (for debugging)
bunx playwright test --headed

# Show HTML report after tests
bunx playwright show-report
```

## 設定ファイル

### Playwright 設定（`frontend/playwright.config.ts`）
```typescript
import { defineConfig, devices } from '@playwright/test';

export default defineConfig({
  testDir: './tests',
  testMatch: '**/*-lifecycle.e2e.test.ts',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [['list']],
  webServer: {
    command: 'sleep 1',
    url: 'http://127.0.0.1:27402',
    reuseExistingServer: true,
    timeout: 120_000,
  },
  use: {
    baseURL: 'http://127.0.0.1:27402',
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
    video: 'retain-on-failure',
  },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
  ],
});
```

## よくある問題とトラブルシューティング

### 1. ブラウザーが見つからない

nix flake の開発環境をセットアップする必要があります

```bash
nix develop
```

### 2. テストの分離の問題
デフォルトでは、テストはブラウザーコンテキストを共有します。
適切に分離するには、各テストで次のことを行うべきです：
- 新しいブラウザーコンテキストを使用する
- テスト間で localStorage/cookie をクリアする
- 必要に応じてデータベースの状態をリセットする

### 3. ネットワークプロキシの問題
ローカルアドレスに対してプロキシをバイパスするようにしてください：
```bash
export NO_PROXY="localhost,127.0.0.1,::1"
export no_proxy="localhost,127.0.0.1,::1"
```

### 4. サーバーが準備できていない
`playwright.config.ts` の `webServer` 設定は `reuseExistingServer: true` を使用しており、サーバーが `http://127.0.0.1:27402` にあることを想定しています。
テストの前にバックエンドが起動していることを確認してください。

## デバッグのコツ

1. **ブラウザーのコンソールを確認する**：`page.on('console', msg => console.log(msg.text()))`
2. **ネットワークエラーを取得する**：`page.on('response', r => r.status() >= 400 && console.log(r.url(), r.status()))`
3. **スクリーンショットを表示する**：`test-results/<test-name>/test-failed-1.png`
4. **動画を視聴する**：`test-results/<test-name>/video.webm`

## CI/CD 統合

CI/CD パイプラインでは、次のことを確認してください：
1. テストの前にバックエンドサーバーを起動する
2. CI イメージに Playwright のブラウザーをインストールする
3. 環境変数を正しく設定する
4. テストのタイムアウトを適切に設定する（デフォルトは 30 秒。遅い CI では増やしてください）
