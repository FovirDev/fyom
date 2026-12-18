# Playwright E2E 测试指南

## 概述

本文档描述如何为 fyom 前端运行 Playwright E2E 测试。

测试文件位于 `frontend/tests/` 下

## 前置条件

### 启动后端服务器（必需）
E2E 测试要求在端口 27402 上有一个正在运行的 fyom 后端服务器

```bash
# 1. Build the Go backend
cd fyom && CGO_ENABLED=0 go build -o /tmp/fyom-server ./cmd/fyom/

# 2. Start server with a temporary database
FYOM_AUTH_JWT_SECRET=***RE_SECRET=*** /tmp/fyom-server -db-path /tmp/fyom-e2e.db &
```

### 环境变量（必需）
```bash
export PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1
export PLAYWRIGHT_SKIP_VALIDATE_HOST_REQUIREMENTS=true
export NO_PROXY="localhost,127.0.0.1,::1"
export no_proxy="localhost,127.0.0.1,::1"
```

## 运行 Playwright 测试

### 使用 Taskfile（推荐）
```bash
cd fyom && nix develop --command bunx playwright test --config frontend/playwright.config.ts
```

### 直接命令
```bash
cd fyom/frontend
PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 \
PLAYWRIGHT_SKIP_VALIDATE_HOST_REQUIREMENTS=true \
NO_PROXY="localhost,127.0.0.1,::1" \
no_proxy="localhost,127.0.0.1,::1" \
npx playwright test --config playwright.config.ts
```

### 常用测试命令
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

## 配置文件

### Playwright 配置（`frontend/playwright.config.ts`）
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

## 常见问题与故障排查

### 1. 找不到浏览器

需要先搭建 nix flake 开发环境

```bash
nix develop
```

### 2. 测试隔离问题
默认情况下，测试共享浏览器上下文。
为了实现正确的隔离，每个测试都应：
- 使用全新的浏览器上下文
- 在测试之间清除 localStorage/cookie
- 如有需要，重置数据库状态

### 3. 网络代理问题
确保对本地地址绕过代理：
```bash
export NO_PROXY="localhost,127.0.0.1,::1"
export no_proxy="localhost,127.0.0.1,::1"
```

### 4. 服务器未就绪
`playwright.config.ts` 中的 `webServer` 配置使用了 `reuseExistingServer: true`，并期望服务器位于 `http://127.0.0.1:27402`。
请确保后端在测试之前已经运行。

## 调试技巧

1. **检查浏览器控制台**：`page.on('console', msg => console.log(msg.text()))`
2. **捕获网络错误**：`page.on('response', r => r.status() >= 400 && console.log(r.url(), r.status()))`
3. **查看截图**：`test-results/<test-name>/test-failed-1.png`
4. **观看视频**：`test-results/<test-name>/video.webm`

## CI/CD 集成

对于 CI/CD 流水线，请确保：
1. 后端服务器在测试之前启动
2. CI 镜像中已安装 Playwright 浏览器
3. 环境变量已正确设置
4. 测试超时已适当配置（默认 30 秒，对于较慢的 CI 请增大该值）
