# 媒体库访问安全模型

本文描述 fyom 如何在其授权域中实施按用户的媒体库访问控制、`allowed_libraries` 如何被解释、预签名媒体 URL 如何被校验，以及运营者在撤销媒体库访问权限时应预期的结果。

任何改动以下文件的人都必须阅读本文：

- `internal/middleware/permissions.go`
- `internal/middleware/presign.go`
- `pkg/presign/presign.go`
- `internal/handler/media.go`
- `internal/server/server.go`

---

## 1. 授权域

fyom 有三个相关但彼此独立的授权域，绝不能把它们合并成一个心智模型。

| 授权域 | 守卫方 | 携带内容 | 用途 |
|-------|------------|---------|----------|
| **JWT 用户 API** | `AuthMiddlewareWithUserRepo` + `ResolvePermissions` | 用户身份、角色、允许的媒体库 ID | `/api/v1/library/*`、`/api/v1/libraries`、`/api/v1/media/{id}/progress`、`/api/v1/media/{id}/status` |
| **JWT 管理 API** | `AuthMiddlewareWithUserRepo` + `RequireAdmin` | 用户身份、角色 | `/api/v1/admin/*`、仅管理员可用的导入/删除路由 |
| **预签名媒体** | `RequireValidPresign` | 与路径绑定、限时有效的 HMAC 签名 | `/api/v1/media/{id}/{stream,poster,backdrop,logo}` |

之所以存在预签名域，是因为 `<img>` 和 `<video>` 标签无法可靠地发送 `Authorization` 头。因此，预签名 URL 是一种能力令牌（capability token）：持有有效 URL 即有权在限定时间内对签名所针对的确切资源路径直接进行 `GET` 或 `HEAD` 访问。

JWT 用户 API 与预签名媒体 API 通过唯一的把关点（chokepoint）来协调：

```go
middleware.IsLibraryAllowed(r, libraryID)
````

该函数同时理解由 JWT 推导出的媒体库权限和已校验的预签名媒体请求。

***

## 2. `allowed_libraries` 的语义

`ResolvePermissions` 加载当前用户的媒体库权限，并将其以 `allowed_libraries` 的名称存入请求上下文。

该上下文值有三种不同的状态，绝不能混为一谈：

| 值                               | 含义                                   | 哪些人会得到该值                       |
| -------------------------------- | -------------------------------------- | -------------------------------------- |
| `nil`                            | 不受限访问；不应用任何媒体库过滤       | `admin` 角色和保留的 `owner` 角色      |
| `[]string{}` 非 nil 空切片       | 无任何媒体库访问权限；失败即拒绝       | 没有任何媒体库权限的普通用户           |
| `[]string{"lib-A", ...}`         | 仅限所列媒体库 ID                      | 拥有显式授权的普通用户                 |

### 失败即拒绝的默认行为

如果某个请求尚未经过 `ResolvePermissions`，`GetAllowedLibraryIDs` 会应用以下规则：

* 特权角色（`admin` 或保留的 `owner`）-> `nil`，不受限
* 其他任何角色 -> `[]string{}`，无访问权限

这是代码库中最重要的安全属性：

> 遗漏挂载中间件绝不能悄悄授予不受限的访问权限。

合法跳过 `ResolvePermissions` 的路由（例如预签名媒体路由组）改为依赖 `RequireValidPresign` 和 `IsPresignedAccess`。

***

## 3. `IsLibraryAllowed` 如何判定

处理函数应调用 `IsLibraryAllowed(r, libraryID)` 来检查媒体库访问权限。其判定树如下：

```text
1. libraryID == ""                       -> false
2. IsPresignedAccess(r) == true          -> true
3. GetAllowedLibraryIDs(r):
     nil                                 -> true
     []                                  -> false
     [..]                                -> true iff libraryID is in the list
```

第 2 步的含义是：

```text
The request path already passed HMAC validation in RequireValidPresign.
```

`IsLibraryAllowed` 本身不校验签名。它信任只由 `RequireValidPresign` 在校验成功后设置的上下文标记。

正因如此，预签名媒体路由组无需挂载 `AuthMiddlewareWithUserRepo` 或 `ResolvePermissions` 也是安全的。未通过预签名校验的请求会被中间件以 `403` 拒绝，绝不会到达媒体处理函数。

***

## 4. 处理函数层面的强制检查

每个媒体端点都通过 `internal/handler/media.go` 中的两个辅助函数之一来强制检查媒体库访问权限。

### `getAccessibleMediaItem(w, r, id)`

该辅助函数：

1. 按 ID 加载媒体条目
2. 校验 `IsLibraryAllowed(r, item.LibraryID)`
3. 访问被拒绝时返回 `404 "resource not found"`

对于被拒绝的媒体资源，处理函数有意返回 `404` 而不是 `403`。这是防枚举行为：用户无法通过探测媒体 ID 来发现自己无权访问的媒体库中存在哪些资源。

### `filterMediaItemsByAllowedLibraries(r, items)`

该辅助函数按允许的媒体库 ID 对媒体条目切片进行后置过滤。当针对用户的查询可能返回该用户已无权访问的媒体库中的条目时（例如访问权限被撤销之后），会使用它。

### 强制检查的端点

| 端点                                                   | 机制                                                                                              |
| ------------------------------------------------------ | ------------------------------------------------------------------------------------------------- |
| `GET /api/v1/library`                                  | 通过 `IsLibraryAllowed` 检查可选的 `library_id`；仓库层接收 `allowedIDs`                           |
| `GET /api/v1/library/{id}`                             | `getAccessibleMediaItem`                                                                           |
| `GET /api/v1/library/{id}/episodes`                    | 父级 `getAccessibleMediaItem`、剧集类型守卫、剧集过滤                                              |
| `GET /api/v1/library/by-status`                        | `filterMediaItemsByAllowedLibraries`                                                               |
| `GET /api/v1/library/continue`                         | 在 SQL 层按允许的媒体库 ID 过滤                                                                    |
| `GET /api/v1/libraries`                                | 按 `allowedIDs` 过滤媒体库列表                                                                    |
| `PUT /api/v1/media/{id}/progress`                      | `getAccessibleMediaItem`、剧集类型守卫、进度校验                                                   |
| `PUT /api/v1/media/{id}/status`                        | `getAccessibleMediaItem`                                                                           |
| `GET /api/v1/media/{id}/status`                        | `getAccessibleMediaItem`                                                                           |
| `GET /api/v1/library/jobs/{id}`                        | `IsLibraryAllowed(r, job.LibraryID)`                                                               |
| `DELETE /api/v1/library/{id}`                          | 仅管理员路由门控加 `IsUnrestrictedLibraryAccess`                                                   |
| `POST /api/v1/library/import`                          | 仅管理员路由门控加 `IsUnrestrictedLibraryAccess` 和 `IsLibraryAllowed(r, req.LibraryID)`          |
| `GET /api/v1/media/{id}/{stream,poster,backdrop,logo}`  | `RequireValidPresign` 加 `getAccessibleMediaItem`（后者遵循 `IsPresignedAccess`）                |

`ServeContent` 是一个不执行任何权限检查的底层原语。每个调用方在调用它之前都必须校验媒体库访问权限。

获准的调用方有：

* `Stream`
* `Poster`
* `ServeBackdrop`
* `ServeLogo`

每一个都必须在发送字节之前调用 `getAccessibleMediaItem`。

***

## 5. 纵深防御：路由层门控

路由表会施加独立于处理函数逻辑的额外门控。

### 管理路由

```text
/api/v1/admin/*
```

这些路由使用：

```go
AuthMiddlewareWithUserRepo
RequireAdmin
```

它们不使用 `ResolvePermissions`。

`RequireAdmin` 只接受：

```text
admin
```

保留的 `owner` 角色可以通过媒体库访问检查，但目前无法通过 `RequireAdmin`。

当前任何代码路径都不应生成 `owner` 角色。在 owner 角色被正式引入之前，必须将 `owner` 视为保留角色，登录、注册或用户管理流程绝不能发出该角色。

### 仅限管理员的用户路由

这些路由挂载在已认证用户路由组内，但被 `RequireAdmin` 包裹：

```text
POST   /api/v1/library/import
DELETE /api/v1/library/{id}
```

它们还会执行处理函数层面的检查。这是有意为之的纵深防御。

### 预签名媒体路由

```text
/api/v1/media/{id}/{stream,poster,backdrop,logo}
```

这些路由使用：

```go
RequireValidPresign
```

它们不使用 JWT 认证或 `ResolvePermissions`。

这是有意为之的。浏览器通过 `<img>` 和 `<video>` 标签获取这些资源，而 Authorization 头在这些场景下并不可靠。

***

## 6. 预签名 URL 契约

预签名 URL 由以下代码生成：

```go
presign.Signer.Generate(basePath)
```

其形式为：

```text
{basePath}?exp={unix-seconds}&sig={hex-hmac-sha256}
```

HMAC 与以下内容绑定：

```text
method + path + exp
```

规范字符串为：

```text
{METHOD}
{PATH}
{EXP}
```

### 方法归一化

`METHOD` 按以下方式归一化：

* 空方法 -> `GET`
* `GET` -> `GET`
* `HEAD` -> `GET`
* 其他方法保持各自独立

`GET` 和 `HEAD` 有意共享同一签名，因为浏览器和中间代理可能会用 `HEAD` 探测以 `GET` 签名的资源。

### 路径归一化

`PATH` 即 URL 路径。查询字符串在签名前会被剥离。

这意味着客户端可以在路径之后添加不相关的查询参数，只要签名的路径和 `exp` 仍然有效即可。签名不会授权其他路径。

### 过期校验

当以下任一条件成立时，`ValidateMethod` 会拒绝签名：

* signer 为 nil
* signer 密钥为空
* 路径归一化后为空
* `exp` 缺失或不是数字
* `sig` 缺失或不是十六进制
* `now > exp`
* `exp > now + expirySeconds + clockSkewSeconds`
* 解码后的签名与期望的 MAC 经 `hmac.Equal` 比较不相等

远期过期检查可防止接受有效期任意长的令牌，即使其 MAC 在其他方面有效。

### 中间件行为

`RequireValidPresign`：

* 只允许 `GET` 和 `HEAD`
* 以 `405` 和 `Allow: GET, HEAD` 拒绝其他方法
* 以 `403` 拒绝缺失、格式错误、已过期、远期或被篡改的签名
* 失败时设置 `Cache-Control: no-store`
* 成功时设置 `Cache-Control: public, max-age=3600, immutable`
* 以 `IsPresignedAccess=true` 标记请求上下文
* 保存已校验的路径，可通过 `GetPresignedPath` 取回

***

## 7. 撤销媒体库访问权限不会立即使预签名 URL 失效

这是该模型中最常被误解的属性：

> 当管理员撤销某个用户的媒体库访问权限时，该用户已获得的任何预签名 URL 在其 `exp` 到期之前仍然有效。

这是有意设计的。

预签名 URL 是一种能力令牌。它就是 `<img>` 和 `<video>` 标签直接获取媒体所需的授权。除非引入撤销机制，否则它无法被追溯性地作废。

处理函数层面 `IsLibraryAllowed` 对 `IsPresignedAccess` 的短路，有意让有效的预签名 URL 不受当前媒体库权限的影响。

### 缓存有效期必须与 URL 有效期保持一致

当前中间件在成功的预签名媒体响应中发送以下头部：

```text
Cache-Control: public, max-age=3600, immutable
```

这与默认的 3600 秒预签名过期时间相匹配。

如果运营者缩短 `expirySeconds`，则必须同时缩短媒体响应的缓存有效期。否则，即使 URL 在一次新的网络请求中无法通过校验，浏览器仍可能继续提供之前缓存的字节，直到 `max-age` 到期。

换句话说：

* 网络授权持续到 `exp`
* 客户端缓存的字节可能直到 `Cache-Control: max-age` 之前都仍然可用

除非明确可以接受更长的客户端缓存窗口，否则请保持这两个窗口一致。

### 如果需要即时撤销

请从以下设计中选择其一：

1. 缩短 `expirySeconds`。这会缩小最大暴露窗口，但会增加预签名的频繁更替。

2. 增加签名版本控制。在签名字符串中包含 `kid` 或 `v` 值，并轮换密钥以使已发出的 URL 失效。

3. 增加拒绝名单。跟踪被撤销的资源令牌或 `(media_id, exp)` 对，并在每个媒体请求上检查它们。

4. 使用按用户的预签名密钥。从按用户的密钥派生 HMAC 密钥，这样撤销某个用户只会使该用户自己的 URL 失效。

当前的默认值，即 3600 秒的共享密钥预签名窗口，是针对自托管媒体目录和资源分发器所做的预期权衡。

***

## 8. 前端权限界面不是安全边界

Web 界面会隐藏当前用户无权访问的媒体库和操作。这仅仅是为了用户体验。

第 4 节列出的每个端点都在后端独立地强制执行访问控制。对未授权的媒体库精心构造原始 HTTP 请求的用户将收到：

* 对隐藏的媒体/媒体库资源返回 `404`
* 对仅限管理员的写操作返回 `403`

绝不要依赖隐藏的界面元素作为访问控制机制。

***

## 9. 桌面引导会话（已移除）

现在已经没有桌面引导会话了。以前的仅限 localhost、无需认证的引导端点（`/api/v1/internal/bootstrap-session` 和 `/api/v1/auth/desktop-bootstrap`）连同生成的首次启动管理员账户以及强制修改密码流程一起被移除了。桌面模式现在遵循与浏览器完全相同的入口语义：匿名用户进入 `/login`，而在全新安装（零用户）时由用户自行注册——第一个账户成为管理员。没有任何端点会在没有凭据的情况下发放会话，这一属性是安全模型的一部分：不要重新引入无需认证的会话发放。

***

## 10. 测试安全模型

以下测试覆盖了安全关键的代码路径。

### 中间件测试

```text
internal/middleware/permissions_test.go
```

覆盖：

* `GetAllowedLibraryIDs`
* `IsLibraryAllowed`
* `ArePermissionsResolved`
* `IsUnrestrictedLibraryAccess`
* 由数据库支撑的 `ResolvePermissions`
* 权限未解析时失败即拒绝的行为
* 预签名访问标记的处理

```text
internal/middleware/presign_test.go
```

覆盖：

* `RequireValidPresign`
* GET 和 HEAD 方法的处理
* 对非 GET/HEAD 方法的拒绝
* 缺失、被篡改、已过期和远期的签名
* 通过 `IsPresignedAccess` 进行的上下文标记
* 通过 `GetPresignedPath` 进行的已校验路径存储

### Presign 包测试

```text
pkg/presign/presign_test.go
```

覆盖：

* `ValidateMethod`
* 方法绑定
* `GET`/`HEAD` 归一化
* 与旧版 `Validate` 的兼容性
* 对已过期和远期过期时间的拒绝
* 路径绑定
* 查询字符串剥离
* 格式错误签名的处理
* 密钥隔离

### 媒体访问集成测试

```text
internal/handler/media_access_test.go
```

通过真实的 chi 路由栈覆盖端到端行为：

* 媒体详情对被拒绝媒体库返回 `404`
* 进度更新对被拒绝媒体库返回 `404`
* 状态读/写对被拒绝媒体库返回 `404`
* 任务状态对被拒绝媒体库返回 `404`
* `GetByStatus` 过滤
* `ContinueWatching` 过滤
* 媒体库列表过滤
* 预签名媒体门控与绕过
* 预签名路径绑定
* 仅限管理员的导入/删除
* 管理员跨媒体库访问
* 缺少 `ResolvePermissions` 时失败即拒绝的行为

### 桌面首次运行

由认证生命周期测试（无效/过期会话绝不会生成凭据）以及随该功能一起移除的 `internal/handler/auth_bootstrap_test.go` 间接覆盖。

***

## 11. 合并前必须完成的验证

更改第 1 节所列的任何文件时，请运行：

```bash
task test
task lint
```

至少以下直接命令必须通过：

```bash
go test ./...
```

如果前端认证、权限界面或媒体播放代码也有改动，请运行：

```bash
cd web
npm run build
```

预期结果：

```text
All commands exit 0.
No permission enforcement tests are skipped.
No presigned media tests are skipped.
```

***

## 12. 严格的维护规则

不要随意更改这些语义：

* 不要对普通用户把缺少 `ResolvePermissions` 视为不受限。
* 不要在 `allowed_libraries` 中把 `nil` 和空切片混为一谈。
* 不要把前端可见性当作权限边界。
* 不要允许预签名 URL 授权写操作。
* 不要在预签名媒体路由组上挂载 `ResolvePermissions`。
* 不要仅仅因为存在路由层门控就移除处理函数层面的检查。
* 除非有意改变防枚举策略，否则不要对隐藏的媒体资源返回 `403`。
* 不要在未更新路由门控、测试和本文档的情况下扩展 `owner` 角色。
