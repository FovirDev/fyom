# ライブラリアクセスのセキュリティモデル

このドキュメントでは、fyom がその認可レルム間でユーザー単位のライブラリアクセスをどのように強制するか、`allowed_libraries` がどのように解釈されるか、プリサインされたメディア URL がどのように検証されるか、そしてライブラリアクセスを取り消す際に運用者が何を期待すべきかを説明します。

次のファイルに手を加える人は必ず読む必要があります：

- `internal/middleware/permissions.go`
- `internal/middleware/presign.go`
- `pkg/presign/presign.go`
- `internal/handler/media.go`
- `internal/server/server.go`

---

## 1. 認可レルム

fyom には、相互に関連しながらも区別される 3 つの認可レルムがあり、それらを 1 つのメンタルモデルにまとめてはいけません。

| レルム | 保護手段 | 保持する情報 | 用途 |
|-------|------------|---------|----------|
| **JWT ユーザー API** | `AuthMiddlewareWithUserRepo` + `ResolvePermissions` | ユーザー ID、ロール、許可されたライブラリ ID | `/api/v1/library/*`、`/api/v1/libraries`、`/api/v1/media/{id}/progress`、`/api/v1/media/{id}/status` |
| **JWT 管理 API** | `AuthMiddlewareWithUserRepo` + `RequireAdmin` | ユーザー ID、ロール | `/api/v1/admin/*`、管理者限定のインポート/削除ルート |
| **プリサイン済みメディア** | `RequireValidPresign` | パスに紐づき、期間が限定された HMAC 署名 | `/api/v1/media/{id}/{stream,poster,backdrop,logo}` |

プリサインのレルムが存在するのは、`<img>` タグと `<video>` タグでは `Authorization` ヘッダーを確実に送信できないためです。したがってプリサイン済み URL はケイパビリティトークン（capability token）です。有効な URL を所持していること自体が、署名されたリソースパスに対する限定期間の直接的な `GET` または `HEAD` アクセスを許可します。

JWT ユーザー API とプリサイン済みメディア API は、単一のチョークポイント（chokepoint）によって整合されます：

```go
middleware.IsLibraryAllowed(r, libraryID)
````

この関数は、JWT 由来のライブラリ権限と、検証済みのプリサイン済みメディアリクエストの両方を理解します。

***

## 2. `allowed_libraries` のセマンティクス

`ResolvePermissions` は現在のユーザーのライブラリ権限を読み込み、それをリクエストコンテキストに `allowed_libraries` として保存します。

このコンテキスト値には 3 つの異なる状態があり、それらを 1 つにまとめてはいけません。

| 値                               | 意味                                   | この値を持つのは誰か                       |
| -------------------------------- | -------------------------------------- | -------------------------------------- |
| `nil`                            | 無制限アクセス。ライブラリのフィルターは適用されない | `admin` ロールおよび予約済みの `owner` ロール |
| `[]string{}` 非 nil の空スライス | ライブラリアクセスなし。フェイルクローズ       | ライブラリ権限を 1 つも持たない一般ユーザー |
| `[]string{"lib-A", ...}`         | 列挙されたライブラリ ID に制限される           | 明示的な許可を持つ一般ユーザー               |

### フェイルクローズのデフォルト

あるリクエストに対して `ResolvePermissions` が実行されていない場合、`GetAllowedLibraryIDs` は次のルールを適用します：

* 特権ロール（`admin` または予約済みの `owner`）-> `nil`（無制限）
* その他のロール -> `[]string{}`（アクセスなし）

これはコードベースにおいて最も重要なセキュリティ特性です：

> ミドルウェアのマウント忘れが、無制限アクセスを黙って許可することは決してあってはなりません。

プリサイン済みメディアグループのように、正当な理由で `ResolvePermissions` をスキップするルートは、代わりに `RequireValidPresign` と `IsPresignedAccess` に依存します。

***

## 3. `IsLibraryAllowed` の判定方法

ハンドラーは `IsLibraryAllowed(r, libraryID)` を呼び出してライブラリアクセスを確認する必要があります。その判定ツリーは次のとおりです：

```text
1. libraryID == ""                       -> false
2. IsPresignedAccess(r) == true          -> true
3. GetAllowedLibraryIDs(r):
     nil                                 -> true
     []                                  -> false
     [..]                                -> true iff libraryID is in the list
```

ステップ 2 の意味は次のとおりです：

```text
The request path already passed HMAC validation in RequireValidPresign.
```

`IsLibraryAllowed` 自体は署名を検証しません。それは、`RequireValidPresign` が検証に成功した場合にのみ設定するコンテキストマーカーを信頼します。

このため、プリサイン済みメディアのルートグループは、`AuthMiddlewareWithUserRepo` や `ResolvePermissions` をマウントしなくても安全です。プリサインの検証に失敗したリクエストはミドルウェアによって `403` で拒否され、メディアハンドラーに到達することはありません。

***

## 4. ハンドラーレベルの強制

すべてのメディアエンドポイントは、`internal/handler/media.go` にある 2 つのヘルパーのいずれかを通じてライブラリアクセスを強制します。

### `getAccessibleMediaItem(w, r, id)`

このヘルパーは：

1. ID でメディアアイテムを読み込む
2. `IsLibraryAllowed(r, item.LibraryID)` を検証する
3. アクセスが拒否された場合 `404 "resource not found"` を返す

拒否されたメディアリソースに対して、ハンドラーは意図的に `403` ではなく `404` を返します。これは列挙防止（anti-enumeration）の挙動です。ユーザーはメディア ID を探ることで、アクセスできないライブラリ内にどのリソースが存在するかを発見することができません。

### `filterMediaItemsByAllowedLibraries(r, items)`

このヘルパーは、許可されたライブラリ ID に基づいてメディアアイテムのスライスを後処理でフィルタリングします。ユーザー固有のクエリが、ユーザーがもはやアクセスできなくなったライブラリのアイテムを返す可能性がある場合（たとえばアクセスが取り消された後）に使用されます。

### 強制が適用されるエンドポイント

| エンドポイント                                           | 仕組み                                                                                             |
| ------------------------------------------------------ | ------------------------------------------------------------------------------------------------- |
| `GET /api/v1/library`                                  | オプションの `library_id` を `IsLibraryAllowed` でチェック。リポジトリは `allowedIDs` を受け取る               |
| `GET /api/v1/library/{id}`                             | `getAccessibleMediaItem`                                                                           |
| `GET /api/v1/library/{id}/episodes`                    | 親の `getAccessibleMediaItem`、ショータイプのガード、エピソードのフィルタリング                                   |
| `GET /api/v1/library/by-status`                        | `filterMediaItemsByAllowedLibraries`                                                               |
| `GET /api/v1/library/continue`                         | 許可されたライブラリ ID を用いた SQL 層のフィルター                                                   |
| `GET /api/v1/libraries`                                | `allowedIDs` でライブラリ一覧をフィルタリング                                                      |
| `PUT /api/v1/media/{id}/progress`                      | `getAccessibleMediaItem`、ショータイプのガード、進捗の検証                                           |
| `PUT /api/v1/media/{id}/status`                        | `getAccessibleMediaItem`                                                                           |
| `GET /api/v1/media/{id}/status`                        | `getAccessibleMediaItem`                                                                           |
| `GET /api/v1/library/jobs/{id}`                       | `IsLibraryAllowed(r, job.LibraryID)`                                                               |
| `DELETE /api/v1/library/{id}`                         | 管理者限定のルートゲートに加えて `IsUnrestrictedLibraryAccess`                                     |
| `POST /api/v1/library/import`                         | 管理者限定のルートゲートに加えて `IsUnrestrictedLibraryAccess` と `IsLibraryAllowed(r, req.LibraryID)` |
| `GET /api/v1/media/{id}/{stream,poster,backdrop,logo}`  | `RequireValidPresign` に加えて、`IsPresignedAccess` を考慮する `getAccessibleMediaItem`                        |

`ServeContent` は権限チェックを行わない低レベルのプリミティブです。呼び出し側はすべて、呼び出す前にライブラリアクセスを検証しなければなりません。

許可された呼び出し元は次のとおりです：

* `Stream`
* `Poster`
* `ServeBackdrop`
* `ServeLogo`

それぞれが、バイト列を送信する前に `getAccessibleMediaItem` を呼び出さなければなりません。

***

## 5. 多層防御：ルートレイヤーのゲート

ルートテーブルは、ハンドラーのロジックとは独立した追加のゲートを適用します。

### 管理ルート

```text
/api/v1/admin/*
```

これらのルートが使用するのは：

```go
AuthMiddlewareWithUserRepo
RequireAdmin
```

`ResolvePermissions` は使用しません。

`RequireAdmin` が受け付けるのは次のみです：

```text
admin
```

予約済みの `owner` ロールはライブラリアクセスのチェックでは受け入れられますが、現時点では `RequireAdmin` を通過しません。

現時点のどのコードパスも `owner` ロールを発行すべきではありません。owner ロールが正式に導入されるまで、`owner` は予約済みとして扱い、ログイン、登録、ユーザー管理のフローから発行してはなりません。

### 管理者限定のユーザールート

これらのルートは認証済みユーザーグループ内にマウントされていますが、`RequireAdmin` でラップされています：

```text
POST   /api/v1/library/import
DELETE /api/v1/library/{id}
```

これらはハンドラーレベルのチェックも行います。これは意図的な多層防御です。

### プリサイン済みメディアルート

```text
/api/v1/media/{id}/{stream,poster,backdrop,logo}
```

これらのルートが使用するのは：

```go
RequireValidPresign
```

JWT 認証や `ResolvePermissions` は使用しません。

これは意図的なものです。ブラウザーはこれらのリソースを `<img>` タグと `<video>` タグ経由で取得し、そこでは Authorization ヘッダーが確実に機能しないためです。

***

## 6. プリサイン済み URL の契約

プリサイン済み URL は次のコードで生成されます：

```go
presign.Signer.Generate(basePath)
```

その形式は次のとおりです：

```text
{basePath}?exp={unix-seconds}&sig={hex-hmac-sha256}
```

HMAC は次の内容に紐づきます：

```text
method + path + exp
```

正規化文字列は次のとおりです：

```text
{METHOD}
{PATH}
{EXP}
```

### メソッドの正規化

`METHOD` は次のように正規化されます：

* 空のメソッド -> `GET`
* `GET` -> `GET`
* `HEAD` -> `GET`
* その他のメソッドはそれぞれ区別されます

`GET` と `HEAD` が意図的に同じ署名を共有するのは、ブラウザーや中間システムが `GET` 向けに署名されたリソースを `HEAD` で探索する場合があるためです。

### パスの正規化

`PATH` は URL のパスです。クエリ文字列は署名の前に取り除かれます。

つまり、署名されたパスと `exp` が有効である限り、クライアントはパスの後ろに無関係なクエリパラメーターを追加できます。署名は別のパスを許可するものではありません。

### 有効期限の検証

次のいずれかの条件が成り立つ場合、`ValidateMethod` は署名を拒否します：

* signer が nil
* signer のシークレットが空
* パスが正規化の結果空になる
* `exp` が存在しないか数値でない
* `sig` が存在しないか 16 進数でない
* `now > exp`
* `exp > now + expirySeconds + clockSkewSeconds`
* デコードされた署名が期待される MAC と `hmac.Equal` で等しくない

遠い将来の有効期限チェックは、MAC がそれ以外の点で有効であっても、任意に長寿命なトークンの受け入れを防ぎます。

### ミドルウェアの挙動

`RequireValidPresign` は：

* `GET` と `HEAD` のみを許可する
* その他のメソッドを `405` と `Allow: GET, HEAD` で拒否する
* 存在しない、不正な形式、期限切れ、遠い将来、改ざんされた署名を `403` で拒否する
* 失敗時に `Cache-Control: no-store` を設定する
* 成功時に `Cache-Control: public, max-age=3600, immutable` を設定する
* リクエストコンテキストに `IsPresignedAccess=true` のマークを付ける
* 検証済みのパスを保存し、`GetPresignedPath` で取得できるようにする

***

## 7. ライブラリアクセスの取り消しはプリサイン済み URL を即座に無効にしない

これはこのモデルで最も誤解されやすい特性です：

> 管理者がユーザーのライブラリアクセスを取り消しても、そのユーザーがすでに取得していたプリサイン済み URL は、その `exp` に達するまで有効なままです。

これは仕様です。

プリサイン済み URL はケイパビリティトークンです。それは `<img>` タグと `<video>` タグによるメディアの直接取得に対する認可です。失効させる仕組みを導入しない限り、遡って無効化することはできません。

ハンドラーレベルの `IsLibraryAllowed` における `IsPresignedAccess` に対するショートサーキットは、有効なプリサイン済み URL を、現在のライブラリ権限に関係なく意図的に尊重します。

### キャッシュの有効期間は URL の有効期間に合わせる必要がある

現在のミドルウェアは、プリサイン済みメディアのレスポンスが成功した際に次のヘッダーを送信します：

```text
Cache-Control: public, max-age=3600, immutable
```

これはデフォルトのプリサイン有効期限である 3600 秒と一致しています。

運用者が `expirySeconds` を短縮する場合は、メディアレスポンスのキャッシュ有効期間も短縮しなければなりません。そうしないと、URL が新規のネットワークリクエストでは検証に失敗する場合でも、ブラウザーは `max-age` の期限が切れるまで以前にキャッシュされたバイト列を使い続ける可能性があります。

言い換えると：

* ネットワーク上の認可は `exp` まで持続する
* クライアント側でキャッシュされたバイト列は `Cache-Control: max-age` まで使用可能なままの場合がある

クライアント側のより長いキャッシュ期間が明示的に許容できる場合を除き、この 2 つの期間を一致させてください。

### 即時の失効が必要な場合

次のいずれかの設計を選択してください：

1. `expirySeconds` を短縮する。これにより最大の露出期間は短くなりますが、プリサインの更新頻度が増えます。

2. 署名のバージョン管理を追加する。署名文字列に `kid` または `v` の値を含め、シークレットをローテーションして発行済みの URL を無効化します。

3. デニーリストを追加する。取り消されたリソーストークンまたは `(media_id, exp)` のペアを記録し、すべてのメディアリクエストでチェックします。

4. ユーザー単位のプリサインキーを使用する。HMAC キーをユーザー単位のシークレットから導出し、ユーザーを取り消すとそのユーザーの URL のみが無効になるようにします。

現在のデフォルトである、共有シークレットによる 3600 秒のプリサイン期間は、セルフホストのメディアカタログとリソースディスパッチャーにとって意図されたトレードオフです。

***

## 8. フロントエンドの権限 UI はセキュリティ境界ではない

Web UI は、現在のユーザーがアクセスできないライブラリや操作を非表示にします。これは UX のためだけのものです。

セクション 4 に列挙したすべてのエンドポイントは、バックエンドで独立してアクセスを強制します。権限のないライブラリに対して生の HTTP リクエストを組み立てたユーザーは、次の応答を受け取ります：

* 非表示のメディア/ライブラリリソースに対しては `404`
* 管理者限定の書き込みに対しては `403`

非表示の UI 要素をアクセス制御の仕組みとして頼ってはいけません。

***

## 9. デスクトップのブートストラップセッション（廃止）

デスクトップのブートストラップセッションはもう存在しません。以前の未認証・localhost 限定のブートストラップエンドポイント（`/api/v1/internal/bootstrap-session` と `/api/v1/auth/desktop-bootstrap`）は、生成される初回起動時の管理者アカウントとパスワード変更の強制フローとともに削除されました。デスクトップモードは現在、ブラウザーとまったく同じエントリーのセマンティクスに従います。匿名ユーザーは `/login` に到達し、新規インストール（ユーザーが 0 人）では自分で登録します。最初のアカウントが管理者になります。資格情報なしでセッションを発行するエンドポイントは存在せず、その特性はセキュリティモデルの一部です。未認証のセッション発行を再導入しないでください。

***

## 10. セキュリティモデルのテスト

セキュリティ上重要なコードパスは、次のテストでカバーされています。

### ミドルウェアのテスト

```text
internal/middleware/permissions_test.go
```

カバーする範囲：

* `GetAllowedLibraryIDs`
* `IsLibraryAllowed`
* `ArePermissionsResolved`
* `IsUnrestrictedLibraryAccess`
* DB に支えられた `ResolvePermissions`
* 権限が解決されていない場合のフェイルクローズの挙動
* プリサイン済みアクセスのマーカー処理

```text
internal/middleware/presign_test.go
```

カバーする範囲：

* `RequireValidPresign`
* GET と HEAD のメソッド処理
* GET/HEAD 以外のメソッドの拒否
* 存在しない、改ざんされた、期限切れの、遠い未来の署名
* `IsPresignedAccess` によるコンテキストへのマーク付け
* `GetPresignedPath` による検証済みパスの格納

### Presign パッケージのテスト

```text
pkg/presign/presign_test.go
```

カバーする範囲：

* `ValidateMethod`
* メソッドのバインディング
* `GET`/`HEAD` の正規化
* 旧来の `Validate` との互換性
* 期限切れおよび遠い未来の有効期限の拒否
* パスのバインディング
* クエリ文字列の除去
* 不正な形式の署名の処理
* キーの分離

### メディアアクセスの統合テスト

```text
internal/handler/media_access_test.go
```

実際の chi のルートスタックを通じてエンドツーエンドの挙動をカバーします：

* メディア詳細における拒否されたライブラリに対する `404`
* 進捗更新における拒否されたライブラリに対する `404`
* ステータスの読み取り/書き込みにおける拒否されたライブラリに対する `404`
* ジョブステータスにおける拒否されたライブラリに対する `404`
* `GetByStatus` のフィルタリング
* `ContinueWatching` のフィルタリング
* ライブラリ一覧のフィルタリング
* プリサイン済みメディアのゲーティングとバイパス
* プリサイン済みパスのバインディング
* 管理者限定のインポート/削除
* 管理者によるライブラリをまたぐアクセス
* `ResolvePermissions` が存在しない場合のフェイルクローズの挙動

### デスクトップの初回起動

認証ライフサイクルのテスト（無効または期限切れのセッションは決して資格情報を発行しない）と、この機能とともに削除された `internal/handler/auth_bootstrap_test.go` によって間接的にカバーされています。

***

## 11. マージ前に必須の検証

セクション 1 に列挙したいずれかのファイルを変更する場合は、次を実行します：

```bash
task test
task lint
```

少なくとも次の直接コマンドが成功しなければなりません：

```bash
go test ./...
```

フロントエンドの認証、権限 UI、またはメディア再生のコードも変更した場合は、次を実行します：

```bash
cd web
npm run build
```

期待される結果：

```text
All commands exit 0.
No permission enforcement tests are skipped.
No presigned media tests are skipped.
```

***

## 12. 厳格なメンテナンスルール

これらのセマンティクスを安易に変更しないでください：

* 一般ユーザーに対して `ResolvePermissions` の欠落を無制限として扱わない。
* `allowed_libraries` の `nil` と空スライスを混同しない。
* フロントエンドの可視性を権限の境界として使用しない。
* プリサイン済み URL に書き込み操作を許可させない。
* プリサイン済みメディアのルートグループに `ResolvePermissions` をマウントしない。
* ルートレイヤーのゲートが存在するからといって、ハンドラーレベルのチェックを取り除かない。
* 列挙防止ポリシーを意図的に変更するのでない限り、非表示のメディアリソースに対して `403` を返さない。
* ルートゲート、テスト、およびこのドキュメントを更新せずに `owner` ロールを拡張しない。
