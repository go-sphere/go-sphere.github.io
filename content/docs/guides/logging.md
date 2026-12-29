---
title: Logging
weight: 43
---

Sphere's `log` package is a backend-agnostic structured logger. Package-level `Debug` / `Info` / `Warn` / `Error` calls go through a global logger that starts as a stdio backend (logfmt on stdout, Error+ on stderr). Call `log.InitWithBackends` early in `main`, or let `boot.WithLoggerBackend` do it.

Official templates still store a `zapx.Config` in `config.json` and install a zap backend at boot.

## Configuration

Configure the zap backend through your `config.json` file:

```json
{
  "log": {
    "level": "info",
    "console": {
      "disable": false
    },
    "file": {
      "file_name": "app.log",
      "max_size": 100,
      "max_backups": 3,
      "max_age": 28
    }
  }
}
```

### Configuration Options

- `level`: Minimum log level for zap (`debug`, `info`, `warn`, `error`). `log.WithMinLevel` passed to `zapx.NewBackend` overrides it. An invalid value means `info`, with a warning on stderr.
- `console.disable`: Disable console output (default: `false`)
- `file`: File logging configuration (optional)
  - `file_name`: Log file path. Empty disables the file sink.
  - `max_size`: Max file size in MB before rotation
  - `max_backups`: Number of backup files to keep
  - `max_age`: Days to retain old files

## Initialization

```go
import (
    "github.com/go-sphere/sphere/core/boot"
    "github.com/go-sphere/sphere/log"
    "github.com/go-sphere/sphere/log/zapx"
)

func main() {
    backend := zapx.NewBackend(conf.Log, log.WithAttrs(map[string]any{
        "service": "user-api",
        "version": version,
    }))
    err := boot.Run(conf, app, boot.WithLoggerBackend(backend))
}
```

`WithLoggerBackend` installs the backend before start and syncs it after stop. If the backend implements `SlogLogger`, as `zapx.Backend` does, it also becomes the default `log/slog` handler: records from libraries that log through `slog` or the standard `log` package are written like your own entries, with the attrs of the request context, and reach every child of a `MultiBackend`. For another backend, install the bridge yourself with `slog.SetDefault(slog.New(log.NewSlogHandler(backend)))`.

The console escapes control characters in a message, so a line break in logged input cannot forge an entry. A message is therefore always one line; log multi-line text as a field or read it in the JSON file.

`WithLoggerBackend` is the only logger option on `boot`; construct the backend explicitly as above.

To install the logger without boot:

```go
log.InitWithBackends(zapx.NewBackend(conf.Log))
defer log.Sync()
```

`InitWithBackends` does not close the previous backend. An empty or all-nil list keeps the current logger and warns on stderr. Pass `log.NewNopBackend()` to discard logs on purpose.

## Basic Usage

```go
log.Debug("Debug message")
log.Info("User created", log.String("user", "john"))
log.Warn("Warning message")
log.Error("Error occurred", log.Err(err))
```

Printf-style helpers exist (`Infof`, `Errorf`, …) but structured fields are preferred.

```go
log.Info("User operation",
    log.String("user_id", "123"),
    log.String("action", "login"),
    log.Duration("duration", time.Since(start)))
```

### Available Field Types

```go
log.String("key", "value")
log.Int("count", 42)
log.Int64("timestamp", time.Now().Unix())
log.Uint64("size", n)
log.Float64("score", 98.5)
log.Bool("success", true)
log.Duration("elapsed", duration)
log.Time("created_at", time.Now())
log.Err(err)                     // key="error"
log.Any("data", complexObject)
log.Group("req", log.String("id", id))
```

Fields are `slog.Attr` values (`log.Attr`).

## Logger Instances

```go
logger := log.With(
    log.WithName("user-service"),
    log.WithAttrs(map[string]any{"component": "api"}),
    log.AddCaller(),
)

logger.Info("Processing request")
```

Context-aware methods (`InfoContext`, `ErrorContext`, …) pass the caller's `context.Context` to the backend. `WrapBackendWithContextMerge` can inject attributes from that context.

### Options

- `log.WithName(name)` — logger name
- `log.AddCaller()` / `log.DisableCaller()` — file:line
- `log.WithAttrs(map[string]any{...})` — attributes on every line
- `log.WithMinLevel(level)` — drop entries below this level. On a logger derived from a zapx backend it can only raise the backend's level.
- `log.WithStackAt(level)` — attach a stack at that level and above. It is **not** a level filter.

`StdioBackend` used to treat `WithStackAt` as a minimum-level filter. Code that relied on that should switch to `WithMinLevel`.

## HTTP Handler Logging

```go
func (s *UserService) CreateUser(ctx context.Context, req *CreateUserRequest) (*User, error) {
    logger := log.With(log.WithAttrs(map[string]any{
        "service": "UserService",
        "method":  "Create",
    }))

    user, err := s.repo.Create(ctx, req)
    if err != nil {
        logger.Error("Database error", log.Err(err))
        return nil, err
    }

    logger.Info("User created", log.String("user_id", user.ID))
    return user, nil
}
```

Keep logging in the service layer. Generated HTTP handlers already go through `httpz`; they do not need per-request `httpx.Context` log calls.

## HTTP Request Logging

`sphere/server/middleware/logger` provides two `httpx` middleware layers over any `log.BaseLogger`:

- `logger.Log(lg)` writes one access entry after the downstream chain and returns the chain's error. The level follows the response status: Error for a 5xx, Info otherwise. An error is recorded as the `error` attr, including one that `httpz.WithJson` rendered. Entries include status, method, path, route, query, client IP, user-agent, and latency. `logger.New(lg, logger.WithoutQuery())` leaves out the query string, and `logger.WithQueryKeys` keeps only the parameters you name; the official templates log no query.
- `logger.RecoveryLog(lg, stack)` recovers a panic, logs it at Error (with a stack when `stack` is true), and finishes the request as HTTP 500 when the response is not committed yet. When the response is already committed it writes nothing more, so the status the client received stands.

Register both at engine scope so they also cover paths no route matched. `stack.Apply` does so in the right order, with a request ID layer around them:

```go
err := stack.Apply(engine, stack.WithLogger(lg))
```

`RecoveryLog` returns nil after recovering on purpose — returning the error would let an enclosing layer write a second response over the committed one — so it must be the innermost recovery layer. With the order above the panic is still logged with its stack by `RecoveryLog`, while the outer `Log` records the request with the status that was actually sent: Error with `status=500` when the response was not committed yet, and Info when a success status had already gone out.

## Best Practices

- Use structured fields instead of `fmt.Sprintf` in the message
- Do not log passwords, tokens, or raw request bodies
- Include operation name and identifiers on error lines
- Prefer `log.Err(err)` over embedding the error in the message

```go
// Good
log.Info("User login",
    log.String("user_id", userID),
    log.String("ip", clientIP))

// Avoid
log.Info(fmt.Sprintf("User %s logged in from %s", userID, clientIP))
```

## Log Collection

File rotation is configured on `zapx.Config.File`. For development, [Logdy](https://github.com/logdyhq/logdy-core) can tail the file. For production, ship the JSON file to Loki or any other collector; Sphere does not own that pipeline. [MariaDB and Loki with Compose](/docs/guides/compose-examples#loki-and-grafana) has an example.

## In-Memory Log Tail

`sphere/log/logbuffer` is a `log.Backend` that retains the last N entries in a ring with monotonically increasing sequence numbers and fans them out to subscribers. Register it alongside the output backends:

```go
logs := logbuffer.New(1024)
log.InitWithBackends(zapx.NewBackend(conf.Log), logs)
```

`Buffer.Subscribe` returns the backfill after a cursor atomically with the live channel, so there is no gap between history and live delivery; `History` reads older entries. A cursor that fell out of the ring (`Truncated`) or entries dropped for a slow subscriber (`Dropped`) are reported explicitly instead of being lost silently. Sequence numbers restart at 1 on process restart, so pair a resume cursor with `Buffer.ID()` and treat a changed ID as a reset. A message or attribute value over 8 KiB is cut there, because requests decide how long a path or a `User-Agent` is. The standard layout uses it for the dashboard log tail.

## Related

- [HTTP Runtime](/docs/guides/http-runtime) — how `httpz` logs panics without leaking them to clients
