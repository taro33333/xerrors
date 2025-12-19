# xerrors

Go 向けの本番環境対応エラーハンドリングパッケージ。標準ライブラリとの完全な互換性を維持しながら、オブザーバビリティを強化します。

## なぜ標準の `errors` ではなく xerrors を使うのか？

標準の `errors` パッケージは意図的にミニマルに設計されています。このシンプルさは多くのユースケースで強みとなりますが、本番システムでは以下のような機能が必要になることがあります：

| 機能 | 標準 `errors` | xerrors |
|------|--------------|---------|
| `errors.Is/As/Unwrap` 互換性 | ✅ | ✅ |
| スタックトレース | ❌ | ✅ (重複排除あり) |
| 構造化エラーコード | ❌ | ✅ (HTTP/gRPC マッピング対応) |
| コンテキストメタデータ | ❌ | ✅ (`WithValue`) |
| ユーザー向け/開発者向けメッセージの分離 | ❌ | ✅ |
| `slog` 連携 | ❌ | ✅ (ネイティブサポート) |
| ホットパスでのリフレクション回避 | N/A | ✅ |

### 設計上の重要な決定

1. **スタックトレースの重複排除**: `pkg/errors` とは異なり、xerrors はエラーの最深部でのみスタックトレースをキャプチャします。エラーを複数回ラップしても、重複したトレースは発生せず、元の障害発生地点のみが記録されます。

2. **コードファーストな設計**: エラーコードは後付けではなく、第一級市民として扱われます。すべてのエラーには HTTP ステータスコードや gRPC コードに簡単にマッピングできる `Code` があります。

3. **関心の分離**: 開発者向けメッセージ（`Error()`）には技術的な詳細を含めることができ、ユーザー向けメッセージ（`UserMessage()`）は UI に安全に表示できます。

4. **パフォーマンス**: ホットパスでリフレクションを使用しません。スタックトレースは遅延評価されます。メタデータは map ではなく slice で保存されます。

## インストール

```bash
go get github.com/taro33333/xerrors
```

## クイックスタート

```go
package main

import (
    "log/slog"
    "os"

    "github.com/taro33333/xerrors"
)

func main() {
    // 新しいエラーを作成
    err := xerrors.New("database connection failed",
        xerrors.WithCode(xerrors.CodeUnavailable),
        xerrors.WithUserMessage("サービスが一時的に利用できません"),
        xerrors.WithValue("host", "db.example.com"),
        xerrors.WithValue("port", 5432),
    )

    // slog でログ出力（自動的に構造化出力）
    logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
    logger.Error("operation failed", xerrors.Attr(err))
}
```

## 基本コンセプト

### エラーの作成

```go
// シンプルなエラー
err := xerrors.New("something went wrong")

// オプション付き
err := xerrors.New("user not found",
    xerrors.WithCode(xerrors.CodeNotFound),
    xerrors.WithUserMessage("リクエストされたユーザーは存在しません"),
    xerrors.WithValue("user_id", 123),
)

// フォーマット付きエラー
err := xerrors.Errorf("failed to process item %d", itemID)
```

### エラーのラップ

```go
// 基本的なラップ
if err != nil {
    return xerrors.Wrap(err, "failed to fetch user")
}

// オプション付きラップ
if err != nil {
    return xerrors.Wrap(err, "database query failed",
        xerrors.WithCode(xerrors.CodeInternal),
        xerrors.WithValue("query", "SELECT * FROM users"),
    )
}

// フォーマット付きラップ
if err != nil {
    return xerrors.Wrapf(err, "failed to process request %s", requestID)
}
```

### エラーコード

xerrors は gRPC ステータスコードに準拠した標準的なエラーコードを提供します：

```go
xerrors.CodeOK                 // 成功
xerrors.CodeCanceled           // 操作がキャンセルされた
xerrors.CodeUnknown            // 不明なエラー
xerrors.CodeInvalidArgument    // 無効な引数
xerrors.CodeDeadlineExceeded   // デッドライン超過
xerrors.CodeNotFound           // リソースが見つからない
xerrors.CodeAlreadyExists      // リソースが既に存在する
xerrors.CodePermissionDenied   // 権限がない
xerrors.CodeResourceExhausted  // レート制限/クォータ超過
xerrors.CodeFailedPrecondition // 前提条件の失敗
xerrors.CodeAborted            // 操作が中断された
xerrors.CodeOutOfRange         // 範囲外
xerrors.CodeUnimplemented      // 未実装
xerrors.CodeInternal           // 内部エラー
xerrors.CodeUnavailable        // サービス利用不可
xerrors.CodeDataLoss           // データ損失
xerrors.CodeUnauthenticated    // 未認証
```

各コードにはプロトコル変換用のメソッドがあります：

```go
code := xerrors.CodeNotFound
code.HTTPStatus()  // 404
code.GRPCCode()    // 5
code.String()      // "NotFound"
code.IsRetryable() // false
```

### 標準ライブラリとの互換性

xerrors は標準の `errors` パッケージと完全に互換性があります：

```go
// errors.Is が動作
var ErrNotFound = xerrors.Sentinel("not found", xerrors.CodeNotFound)

err := xerrors.Wrap(ErrNotFound, "user lookup failed")
if xerrors.Is(err, ErrNotFound) {
    // not found を処理
}

// errors.As が動作
xerr, ok := xerrors.As[*xerrors.Error](err)
if ok {
    fmt.Println(xerr.Code())
}

// errors.Unwrap が動作
cause := xerrors.Unwrap(err)
```

### 情報の抽出

```go
// エラーコードを取得
code := xerrors.GetCode(err)

// ユーザー向けメッセージを取得
userMsg := xerrors.GetUserMessage(err)

// スタックトレースを取得
frames := xerrors.GetStackTrace(err)

// すべてのメタデータを取得
metadata := xerrors.GetMetadata(err)

// HTTP レスポンス用
status, userMsg, code := xerrors.ToHTTPError(err)
```

## slog 連携

xerrors は Go の構造化ロギングとのファーストクラス連携を提供します：

```go
import (
    "log/slog"
    "github.com/taro33333/xerrors"
)

func handler(w http.ResponseWriter, r *http.Request) {
    err := doSomething()
    if err != nil {
        // 方法1: Attr() ヘルパーを使用
        slog.Error("request failed", xerrors.Attr(err))

        // 方法2: xerrors.Error を直接ログ出力（slog.LogValuer を実装）
        slog.Error("request failed", "error", err)
    }
}
```

出力例：

```json
{
  "level": "ERROR",
  "msg": "request failed",
  "error": {
    "message": "failed to fetch user: database connection refused",
    "code": "Unavailable",
    "http_status": 503,
    "user_message": "サービスが一時的に利用できません",
    "metadata": {
      "user_id": 123,
      "host": "db.example.com"
    },
    "stack": "main.fetchUser\n\t/app/user.go:42\nmain.handleRequest\n\t/app/handler.go:28"
  }
}
```

## スタックトレースの重複排除

重要な設計目標は、スタックトレースをエラー作成の最深部で一度だけキャプチャすることです：

```go
func repository() error {
    // ここでスタックトレースがキャプチャされる（最深部）
    return xerrors.New("database error", xerrors.WithCode(xerrors.CodeInternal))
}

func service() error {
    err := repository()
    // 新しいスタックトレースはキャプチャされない - 元のものが保持される
    return xerrors.Wrap(err, "failed to fetch data")
}

func handler() error {
    err := service()
    // まだ新しいスタックトレースはキャプチャされない
    return xerrors.Wrap(err, "request failed")
}

func main() {
    err := handler()
    // GetStackTrace は重複ではなく、repository() からのスタックを返す
    frames := xerrors.GetStackTrace(err)
}
```

この設計により：

- メモリ使用量の削減
- より明確なデバッグ（実際のエラー発生源を表示）
- 繰り返しトレースによるノイズの多いログの回避

## センチネルエラーの定義

`errors.Is` で比較されるべきエラーの場合：

```go
package mypackage

import "github.com/taro33333/xerrors"

var (
    ErrNotFound     = xerrors.Sentinel("resource not found", xerrors.CodeNotFound)
    ErrUnauthorized = xerrors.Sentinel("unauthorized", xerrors.CodeUnauthenticated)
    ErrInvalidInput = xerrors.Sentinel("invalid input", xerrors.CodeInvalidArgument)
)

func GetUser(id string) (*User, error) {
    user, err := db.FindUser(id)
    if err != nil {
        if errors.Is(err, sql.ErrNoRows) {
            return nil, xerrors.Wrap(ErrNotFound, "user not found",
                xerrors.WithValue("user_id", id),
            )
        }
        return nil, xerrors.Wrap(err, "database error")
    }
    return user, nil
}
```

## HTTP ハンドラーの例

```go
func userHandler(w http.ResponseWriter, r *http.Request) {
    user, err := userService.GetUser(r.Context(), userID)
    if err != nil {
        // 開発者向けに完全なエラー詳細をログ出力
        slog.Error("failed to get user", xerrors.Attr(err))

        // クライアントには安全なレスポンスを返す
        status, userMsg, _ := xerrors.ToHTTPError(err)
        http.Error(w, userMsg, status)
        return
    }

    json.NewEncoder(w).Encode(user)
}
```

## パフォーマンスに関する考慮事項

xerrors は本番環境での使用を想定して設計されています：

- **ホットパスでリフレクションなし**: 型アサーションは `reflect` ではなく具象型を使用
- **遅延スタックフレーム解決**: `runtime.CallersFrames` はフレームがアクセスされたときのみ呼び出される
- **最小限のアロケーション**: メタデータは map ではなく slice を使用
- **スタックの重複排除**: エラーチェーンごとにスタックトレースは1つのみ

## 他パッケージとの比較

| パッケージ | スタックトレース | エラーコード | slog 連携 | 標準互換 |
|-----------|----------------|-------------|----------|---------|
| `errors` (標準) | ❌ | ❌ | ❌ | ✅ |
| `pkg/errors` | ✅ | ❌ | ❌ | ✅ |
| `cockroachdb/errors` | ✅ | ❌ | ❌ | ✅ |
| `xerrors` | ✅ | ✅ | ✅ | ✅ |

## ライセンス

MIT License
