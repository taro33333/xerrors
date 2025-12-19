# xerrors

[![Go Reference](https://pkg.go.dev/badge/github.com/taro33333/xerrors.svg)](https://pkg.go.dev/github.com/taro33333/xerrors)

A production-ready error handling package for Go that provides enhanced observability while maintaining full compatibility with the standard library.

[日本語ドキュメント](./README_ja.md)

## Why xerrors instead of standard `errors`?

The standard `errors` package is intentionally minimal. While this simplicity is a strength for many use cases, production systems often need:

| Feature | Standard `errors` | xerrors |
|---------|------------------|---------|
| `errors.Is/As/Unwrap` compatibility | ✅ | ✅ |
| Stack traces | ❌ | ✅ (with deduplication) |
| Structured error codes | ❌ | ✅ (HTTP/gRPC mappable) |
| Contextual metadata | ❌ | ✅ (`WithValue`) |
| User vs developer messages | ❌ | ✅ (separate concerns) |
| `slog` integration | ❌ | ✅ (native support) |
| Zero reflection in hot paths | N/A | ✅ |

### Key Design Decisions

1. **Stack Trace Deduplication**: Unlike `pkg/errors`, xerrors only captures the stack trace at the deepest error origin. When you wrap an error multiple times, you won't get duplicate traces—just the original point of failure.

2. **Code-First Design**: Error codes are first-class citizens, not an afterthought. Every error has a `Code` that maps cleanly to HTTP status codes and gRPC codes.

3. **Separation of Concerns**: Developer messages (`Error()`) can contain technical details, while user messages (`UserMessage()`) are safe to display in UIs.

4. **Performance**: No reflection in hot paths. Stack traces are lazily computed. Metadata is stored in slices, not maps.

## Installation

```bash
go get github.com/taro33333/xerrors
```

## Quick Start

```go
package main

import (
    "log/slog"
    "os"

    "github.com/taro33333/xerrors"
)

func main() {
    // Create a new error
    err := xerrors.New("database connection failed",
        xerrors.WithCode(xerrors.CodeUnavailable),
        xerrors.WithUserMessage("Service temporarily unavailable"),
        xerrors.WithValue("host", "db.example.com"),
        xerrors.WithValue("port", 5432),
    )

    // Log with slog (automatic structured output)
    logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
    logger.Error("operation failed", xerrors.Attr(err))
}
```

## Core Concepts

### Creating Errors

```go
// Simple error
err := xerrors.New("something went wrong")

// With options
err := xerrors.New("user not found",
    xerrors.WithCode(xerrors.CodeNotFound),
    xerrors.WithUserMessage("The requested user does not exist"),
    xerrors.WithValue("user_id", 123),
)

// Formatted error
err := xerrors.Errorf("failed to process item %d", itemID)
```

### Wrapping Errors

```go
// Basic wrap
if err != nil {
    return xerrors.Wrap(err, "failed to fetch user")
}

// Wrap with options
if err != nil {
    return xerrors.Wrap(err, "database query failed",
        xerrors.WithCode(xerrors.CodeInternal),
        xerrors.WithValue("query", "SELECT * FROM users"),
    )
}

// Formatted wrap
if err != nil {
    return xerrors.Wrapf(err, "failed to process request %s", requestID)
}
```

### Error Codes

xerrors provides canonical error codes aligned with gRPC status codes:

```go
xerrors.CodeOK                 // Success
xerrors.CodeCanceled           // Operation canceled
xerrors.CodeUnknown            // Unknown error
xerrors.CodeInvalidArgument    // Invalid argument
xerrors.CodeDeadlineExceeded   // Deadline exceeded
xerrors.CodeNotFound           // Resource not found
xerrors.CodeAlreadyExists      // Resource already exists
xerrors.CodePermissionDenied   // Permission denied
xerrors.CodeResourceExhausted  // Rate limited / quota exceeded
xerrors.CodeFailedPrecondition // Precondition failed
xerrors.CodeAborted            // Operation aborted
xerrors.CodeOutOfRange         // Out of range
xerrors.CodeUnimplemented      // Not implemented
xerrors.CodeInternal           // Internal error
xerrors.CodeUnavailable        // Service unavailable
xerrors.CodeDataLoss           // Data loss
xerrors.CodeUnauthenticated    // Unauthenticated
```

Each code has methods for protocol conversion:

```go
code := xerrors.CodeNotFound
code.HTTPStatus()  // 404
code.GRPCCode()    // 5
code.String()      // "NotFound"
code.IsRetryable() // false
```

### Standard Library Compatibility

xerrors is fully compatible with the standard `errors` package:

```go
// errors.Is works
var ErrNotFound = xerrors.Sentinel("not found", xerrors.CodeNotFound)

err := xerrors.Wrap(ErrNotFound, "user lookup failed")
if xerrors.Is(err, ErrNotFound) {
    // handle not found
}

// errors.As works
xerr, ok := xerrors.As[*xerrors.Error](err)
if ok {
    fmt.Println(xerr.Code())
}

// errors.Unwrap works
cause := xerrors.Unwrap(err)
```

### Extracting Information

```go
// Get error code
code := xerrors.GetCode(err)

// Get user-safe message
userMsg := xerrors.GetUserMessage(err)

// Get stack trace
frames := xerrors.GetStackTrace(err)

// Get all metadata
metadata := xerrors.GetMetadata(err)

// For HTTP responses
status, userMsg, code := xerrors.ToHTTPError(err)
```

## slog Integration

xerrors provides first-class integration with Go's structured logging:

```go
import (
    "log/slog"
    "github.com/taro33333/xerrors"
)

func handler(w http.ResponseWriter, r *http.Request) {
    err := doSomething()
    if err != nil {
        // Option 1: Use Attr() helper
        slog.Error("request failed", xerrors.Attr(err))

        // Option 2: Log xerrors.Error directly (implements slog.LogValuer)
        slog.Error("request failed", "error", err)
    }
}
```

Output:

```json
{
  "level": "ERROR",
  "msg": "request failed",
  "error": {
    "message": "failed to fetch user: database connection refused",
    "code": "Unavailable",
    "http_status": 503,
    "user_message": "Service temporarily unavailable",
    "metadata": {
      "user_id": 123,
      "host": "db.example.com"
    },
    "stack": "main.fetchUser\n\t/app/user.go:42\nmain.handleRequest\n\t/app/handler.go:28"
  }
}
```

## Stack Trace Deduplication

A key design goal is to capture stack traces only once—at the deepest point of error creation:

```go
func repository() error {
    // Stack trace captured here (deepest point)
    return xerrors.New("database error", xerrors.WithCode(xerrors.CodeInternal))
}

func service() error {
    err := repository()
    // No new stack trace captured - preserves the original
    return xerrors.Wrap(err, "failed to fetch data")
}

func handler() error {
    err := service()
    // Still no new stack trace
    return xerrors.Wrap(err, "request failed")
}

func main() {
    err := handler()
    // GetStackTrace returns the stack from repository(), not duplicates
    frames := xerrors.GetStackTrace(err)
}
```

This design:

- Reduces memory usage
- Provides clearer debugging (shows actual error origin)
- Avoids noisy logs with repetitive traces

## Defining Sentinel Errors

For errors that should be compared with `errors.Is`:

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

## HTTP Handler Example

```go
func userHandler(w http.ResponseWriter, r *http.Request) {
    user, err := userService.GetUser(r.Context(), userID)
    if err != nil {
        // Log full error details for developers
        slog.Error("failed to get user", xerrors.Attr(err))

        // Return safe response to client
        status, userMsg, _ := xerrors.ToHTTPError(err)
        http.Error(w, userMsg, status)
        return
    }

    json.NewEncoder(w).Encode(user)
}
```

## Performance Considerations

xerrors is designed for production use:

- **Zero reflection in hot paths**: Type assertions use concrete types, not `reflect`
- **Lazy stack frame resolution**: `runtime.CallersFrames` is only called when frames are accessed
- **Minimal allocations**: Metadata uses slices instead of maps
- **Stack deduplication**: Only one stack trace per error chain

## Comparison with Other Packages

| Package | Stack Traces | Error Codes | slog Integration | Std Compat |
|---------|-------------|-------------|-----------------|------------|
| `errors` (std) | ❌ | ❌ | ❌ | ✅ |
| `pkg/errors` | ✅ | ❌ | ❌ | ✅ |
| `cockroachdb/errors` | ✅ | ❌ | ❌ | ✅ |
| `xerrors` | ✅ | ✅ | ✅ | ✅ |

## License

MIT License
