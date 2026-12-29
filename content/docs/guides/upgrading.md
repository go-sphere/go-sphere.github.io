---
title: Upgrading
weight: 45
---

Newest release first; to skip several versions, read them from the bottom up:

- [v0.1.0](#v010)
- [sphere v0.0.8](#sphere-v008), [sphere v0.0.7](#sphere-v007), [httpx v0.0.6](#httpx-v006)
- [sphere v0.0.6 and httpx v0.0.5](#sphere-v006-and-httpx-v005)

## v0.1.0

The suite is released together as v0.1.0. From here on a breaking change, a behaviour change included, waits for the next minor version; a patch release holds only fixes and additions. `x` makes no such promise.

```bash
go mod edit -droprequire github.com/go-sphere/httpx/stdx  # now a package of httpx
go get github.com/go-sphere/sphere@v0.1.0 github.com/go-sphere/confstore@v0.1.0 \
  github.com/go-sphere/httpx@v0.1.0
# then fix the imports listed below, add x if you need it, and run:
go mod tidy
```

`stdx` keeps its import path, but it is no longer a module of its own. A `go.mod` that requires both `httpx` v0.1.0 and the old `httpx/stdx` fails to build with `ambiguous import`. Add `github.com/go-sphere/telegram-bot@latest` in a Telegram project.

This section starts from `sphere` v0.0.8 and `httpx` v0.0.7. The complete lists are the v0.1.0 sections of each `CHANGELOG.md`, and `sphere/compat/behavior-changes.md`. A project that is close to an official template and runs everything through `boot.Run` usually only needs the version bump. That bump does not include what was fixed in the templates: see [Fixes to Port by Hand](/docs/guides/template-fixes).

### What no longer compiles

Modules whose API is not settled, or which are not actively maintained, moved to [`github.com/go-sphere/x`](https://github.com/go-sphere/x). Each directory there is a module of its own, without tags: `go get github.com/go-sphere/x/mq@latest` records a commit.

| Before | After |
| --- | --- |
| `sphere/mq`, `sphere/mq/memory`, `sphere/mq/redis` | `x/mq`, `x/mq/memory`, `x/mq/redis` |
| `sphere/scheduler`, `sphere/scheduler/cron`, `sphere/scheduler/asynq` | `x/scheduler`, `x/scheduler/cron`, `x/scheduler/asynq` |
| `sphere/search`, `sphere/search/meilisearch` | `x/search`, `x/search/meilisearch` |
| `sphere/server/service/reverseproxy` | `x/reverseproxy` |
| `sphere/utils/exp/captcha` | `x/captcha`; `SendCode` takes a `context.Context` first |
| `task.Manager`, `task.NewManager` in `sphere/core/task` | `taskmanager.Manager`, `taskmanager.NewManager` in `x/taskmanager` |
| `httpx/ginx`, `httpx/echox`, `httpx/fiberx`, `httpx/hertzx` | `x/ginx`, `x/echox`, `x/fiberx`, `x/hertzx`. They are not actively maintained; `httpx/stdx` is the supported adapter. Drop the old modules from `go.mod` as you do `httpx/stdx` |

| Change | What to write instead |
| --- | --- |
| The builder of `cache.GetEx`, `GetObjectEx` and `GetJsonEx` takes a context. | `func(ctx context.Context) (T, error)`. Use this `ctx` in place of the captured one. With `WithSingleflight` it has no deadline, so set a timeout if the work can hang. |
| `memory.Cache.SetAllowAsyncWrites` is removed, and `memory.NewMemoryCacheWithRistretto` loses its last parameter. | Drop the call and the argument; writes are always applied before they return. |
| `stdx.New` returns `*stdx.Engine`, which is an `http.Handler`, instead of `httpx.Engine`. | Drop assertions such as `engine.(http.Handler)`. A variable that also holds another engine needs its type: `var engine httpx.Engine = stdx.New()`. |
| `MiddlewareChain.ComposeOwn` in `httpx` is removed. | Only custom adapters use it: `httpx.NewMiddlewareFallback`, or `httpx.ComposeMiddleware(h, chain.Own())`. |
| `task.WithCleanupTimeout` is removed. | `boot.WithShutdownTimeout`, or the context you pass to `Group.Stop`. |
| `core/task/multierr` and `core/task/scripttask` are removed. | `errors.Join`, and `tasktest.Fake`. |

### What compiles and behaves differently

Check these by hand:

| Change | Who is affected, and what to do |
| --- | --- |
| A route that uses one parameter name twice, such as `/orgs/:id/users/:id`, panics when it is registered, also when a group prefix holds the first. `Param` and `BindURI` used to read different values. | A panic at startup names the route: rename one of the two, in the proto path as well. |
| `stdx` serves TLS when the server given to `WithServer` has a `TLSConfig`. It used to ignore it and answer plain HTTP. | Servers that set one: it has to hold the certificate, or `Start` returns an error. |
| `ginx` and `hertzx`: `ClientIP` ignores `X-Forwarded-For` and `X-Real-IP` until `WithTrustedProxies` is set, as on the other adapters. | Services behind a reverse proxy. Pass `WithTrustedProxies` with the proxy's address, or every request reports the proxy and shares one rate limit. |
| `confstore`: `provider.NewExpandEnv` expands only `${NAME}` and fails when the variable is not set. | Configs that write `$NAME`: use `${NAME}`. An unset variable used to become an empty string. `$` in passwords and bcrypt hashes is now left alone. |
| `boot.WithShutdownTimeout` defaults to 10 seconds instead of 30, and a longer value is no longer capped at 30. | Services that did not set it and need longer to drain. The before-stop hooks and `Stop` each get this long. |
| A task's `Start` context is cancelled after its `Stop` returned, no longer before. | Tasks whose `Stop` waits for work that only watches that context: every shutdown then lasts until the timeout and the process exits with an error. See [below](#a-stop-that-waits-for-starts-context). |
| `task.Group.Start` and `boot.Application.Start` no longer stop the tasks. | Code that runs a group itself: call `Stop` after `Start`, or use `boot.Run`, which needs no change. |
| `DelAll` on `cache/redis` returns `cache.ErrNotSupported`; it used to run `FLUSHDB`. | Wrap the cache in `nscache`, whose `DelAll` clears one namespace, or call `FlushDB` to clear the database on purpose. |
| Access log entries are Error for a 5xx and Info otherwise, and carry the handler's error as `error`. | Alerts on Error-level access entries: a 404 or 401 no longer raises one, a 500 rendered by `httpz.WithJson` now does. A request whose client disconnected is Info. |
| `slog` records go through the whole log backend: every child of a `MultiBackend`, with `request_id` and the other request attrs. | A log view on `logbuffer` now shows what libraries log through `slog`. Remove a hand-written `slog` bridge and use `log.NewSlogHandler(backend)`. |
| `logbuffer` cuts a message or value at 8 KiB, and the zapx console prints a line break in a message as `\n`. | Multi-line messages on the console are one line. The JSON file is unchanged and complete. |
| `ratelimiter.NewRateLimiterByClientIP` counts an IPv6 /64 as one client. | Users who share a /64 share the limit. Use `ratelimiter.NewRateLimiter` for another key. |
| `auth.NewAuthMiddleware` keeps the status of a parser or loader error (500, 403, 429). | Clients or tests that expect 401 for all of them. |
| A field bound to `HEADER` reads the header with hyphens for underscores: `auth_token` binds `auth-token`, no longer `auth_token`. | Clients that send the old name. Rename the header, or keep it with `(sphere.binding.tags) = "header:\"auth_token\""` on the field. Upgrade `protoc-gen-sphere` and `protoc-gen-sphere-binding` together. |
| Failed uploads caused by the client (a broken body, an invalid file name) answer 400 instead of 500. `FormFile` and `MultipartForm` errors do too. | Alerts and tests on those statuses. |
| `fileserver.NewCDNAdapter` checks `PutBase` like `GetBase`: an absolute http(s) URL, or a path such as `/files`. | A base such as `files`, without the leading slash, or one with a query. |
| `ExtractKeyFromURL` strips a path base, so `/files/a.png` gives `a.png`. Up to v0.0.7 it gave `files/a.png`. | Projects with a base such as `/files`: look for stored keys that begin with the base path. |
| `httpz.MatchOperation` panics when an operation is not in the endpoints it is given. It never matched before, so the rate limit or auth it selects did not run. | A panic at startup names the operation: pass the endpoints of the service it belongs to. |
| `idgenerator` waits for the clock after a burst of about 6000 IDs, so that a quick restart with the same `WORKER_ID` does not repeat IDs. | Bulk jobs that generate many IDs at once: 100,000 take about 1.7 seconds. The sustained rate is unchanged. |
| `httpz.WithFormFileReader` limits a chunked upload while reading it, so the whole body may be at most 1 MiB larger than `WithFormMaxSize`. | Forms that send more than 1 MiB of other fields next to the file: raise `WithFormMaxSize`. |
| `cors.NewCORS` answers only preflights, which carry `Origin` and `Access-Control-Request-Method`. It used to answer every `OPTIONS` request with 204. | Health checks or scripts that send a plain `OPTIONS`: it now reaches its route, or gets 405 or 404. Browsers are not affected. |
| `ClientIP` on `stdx` reports an address from `X-Forwarded-For` in canonical form: `::ffff:1.2.3.4` as `1.2.3.4`. | Stored addresses that are compared with it, such as deny lists: convert them with `netip.ParseAddr(s)`, then `Unmap()`. |
| CORS with `"*"` always answers `*`, and preflight-only headers go on preflight responses only. | Clients that relied on an origin being echoed: list the origins without `"*"`. |
| CORS with credentials rejects a wildcard that ends the host, such as `https://example.*` or `http://192.168.1.*:3000`. | `cors.NewCORS` returns an error at startup: list the origins. |
| `echox`: `/users/:id` no longer matches `/users/1/posts`. `echox` and `ginx`: a parameter no longer matches an empty segment. | Routes that relied on it: register a wildcard. |
| Error responses are always labelled `application/json`. | Custom engine error handlers should set the `Content-Type` before they render, as `httpz.AbortWithJsonError` does. |
| `jsoncompressor`: types with a text form (`uuid.UUID`, `net.IP`, `netip.Addr`) are encoded as strings. | Stored payloads with such fields no longer decode. For `telegram-bot` that includes the callback data of buttons sent before the upgrade. |

New, and opt-in: `httpz.WithErrorPolicy`, `httpz.WithStreamShutdown` (an open SSE stream no longer holds up a shutdown, see [Server Streaming](/docs/guides/server-streaming#operations-and-testing)), `boot.RunContext`, `server/middleware/deadline`, `Retry-After` on the 429 of `ratelimiter` (no change needed), `logger.WithoutQuery` and `logger.WithQueryKeys`, `httpx.ServeContent`, `Range` downloads in `storage/fileserver`, and [`field_binder`](https://go-sphere.github.io/protoc-gen-sphere/#field-binders-and-file-uploads) of `protoc-gen-sphere`, with which a request takes an uploaded file.

### A Stop that waits for Start's context

Look at every task whose `Stop` waits on a channel or a `WaitGroup`, and check what ends the goroutine it waits for. If only `Start`'s context does, `Stop` and the context now wait for each other, and the log says `context deadline exceeded` for that task:

```go
func (q *Queue) Start(ctx context.Context) error {
    go q.run(ctx) // returns when ctx ends, then closes q.done
    return nil
}

func (q *Queue) Stop(ctx context.Context) error {
    select {
    case <-q.done: // never closed: ctx is cancelled after Stop
        return nil
    case <-ctx.Done():
        return ctx.Err()
    }
}
```

In the last stage, let `Start` block and leave the waiting to the group, which cancels the context after `Stop` and then waits for `Start` within the same timeout:

```go
func (q *Queue) Start(ctx context.Context) error {
    q.run(ctx)
    return nil
}

func (q *Queue) Stop(context.Context) error { return nil }
```

In an earlier stage `Start` has to return, so keep the goroutine and give it a stop signal of its own, which `Stop` sends before it waits.

## sphere v0.0.6 and httpx v0.0.5

`sphere` v0.0.6 and `httpx` v0.0.5 are a breaking pair. `httpx` collapsed its two middleware forms into one, unified the adapter options that had drifted apart, and stopped validating bound structs; `sphere` migrated its own middleware to the surviving form and moved the official templates to the `stdx` (plain `net/http`) engine.

Generated code is unaffected: handlers use only `httpx.Context` / `Handler` / `Router`, `Bind*`, `Group` / `Handle` and the `httpz` wrappers, and none of those changed shape. Hand-written middleware, engine setup, custom binders, and adapter options are what need attention.

```bash
go get github.com/go-sphere/sphere@v0.0.6
go get github.com/go-sphere/httpx@v0.0.5
go get github.com/go-sphere/httpx/stdx@v0.0.5   # adapters are tagged per module
```

The authoritative lists live in the repositories:

- `httpx/CHANGELOG.md` — every v0.0.5 signature and behavior change, per adapter;
- `sphere/compat/api-incompatibilities.txt` — `apidiff`-visible signature changes;
- `sphere/compat/behavior-changes.md` — same signature, different runtime.

## One middleware form

v0.0.4 had two layer types. v0.0.5 ships one, and it is the composed form:

```go
// v0.0.4
type Middleware func(ctx httpx.Context) error
type Interceptor func(next httpx.Handler) httpx.Handler

// v0.0.5
type Middleware func(next httpx.Handler) httpx.Handler
```

A layer receives the rest of the chain and returns what runs in its place. Move the old body into an inner closure and return `next(ctx)` where it used to return `ctx.Next()`:

```go
// v0.0.4
func RequestID(ctx httpx.Context) error {
    ctx.SetContext(withRequestID(ctx.Context()))
    return ctx.Next()
}

// v0.0.5
func RequestID(next httpx.Handler) httpx.Handler {
    return func(ctx httpx.Context) error {
        ctx.SetContext(withRequestID(ctx.Context()))
        return next(ctx)
    }
}
```

| v0.0.4 | v0.0.5 |
| --- | --- |
| `httpx.Interceptor` | `httpx.Middleware` |
| `httpx.InterceptorScope` | `httpx.MiddlewareScope` |
| `scope.UseInterceptor(...)` | `scope.Use(...)` |
| `httpx.UseInterceptor(scope, ...)` | `scope.Use(...)` |
| `httpx.ComposeInterceptors` | `httpx.ComposeMiddleware` |
| `httpx.InterceptorChain` / `NewInterceptorChain` | `httpx.MiddlewareChain` / `NewMiddlewareChain` |
| `httpx.InterceptorFallback` / `NewInterceptorFallback` | `httpx.MiddlewareFallback` / `NewMiddlewareFallback` |
| `httpx.AsMiddleware`, `httpx.AsInterceptor` | removed — there is nothing to convert |
| `Context.Next()` | removed — call the `next` handler you were given |

The two signatures are unrelated, so every call site that passed the old form is a compile error, never a silent change. Four rules follow from the collapse:

- `Use` layers always run **inside** anything mounted with the adapter's `UseNative`, whatever the registration order. The `Adapt<Framework>Middleware` helpers were removed with it: all of a scope's layers now share one native handler slot, so a native middleware's own continuation would advance past it.
- An inner error is rendered at the route where the chain was composed, not at the failing layer. Read it from the value `next` returns, not only `ctx.StatusCode()`.
- An engine-scope chain also covers unmatched paths (404/405) on all five adapters; a group's chain does not.
- A late `engine.Use` reaches routes an existing group registers afterwards (previously echox/fiberx only).

`sphere/server/middleware` kept its constructor names; their return type is the new form. From v0.0.6 these all return `httpx.Middleware`: `auth.NewAuthMiddleware`, `auth.NewPermissionMiddleware`, `cors.NewCORS`, `(*online.Online).Middleware`, `ratelimiter.NewRateLimiter`, `ratelimiter.NewRateLimiterByClientIP`, `selector.NewSelectorMiddleware`, `logger.Log`, `logger.RecoveryLog`. The `*Interceptor` variants exposed in sphere v0.0.5 were removed — the plain names are the composed form.

## Adapter option renames

| v0.0.4 | v0.0.5 |
| --- | --- |
| `ginx.WithHTTPXErrorHandler(httpx.ErrorHandler)` | `ginx.WithErrorHandler(...)` |
| `hertzx.WithHTTPXErrorHandler(httpx.ErrorHandler)` | `hertzx.WithErrorHandler(...)` |
| `ginx.WithErrorHandler(ginx.ErrorHandler)` | `ginx.WithNativeErrorHandler(...)` |
| `hertzx.WithErrorHandler(hertzx.ErrorHandler)` | `hertzx.WithNativeErrorHandler(...)` |
| `echox.DefaultHTTPErrorHandler` | `echox.DefaultErrorHandler` |
| `ginx.WithServerAddr`, `echox.WithServerAddr` | `WithAddr` |
| `ginx.QueryBinding` | unexported |

`WithErrorHandler` is now `httpx.ErrorHandler` on every adapter and is the portable surface. `DefaultErrorHandler` is each adapter's own default in its **native** shape, so the five signatures differ on purpose and are not interchangeable.

## Bind* no longer validates

Adapters used to run go-playground/validator over the `binding` tag after a successful decode. That made the multi-source binding generated code uses impossible:

```go
struct {
    Name string `json:"name"`
    ID   string `uri:"id" binding:"required"`
}
```

The generated sequence `BindJSON` → `BindHeader` → `BindQuery` → `BindURI` failed with 400 at `BindJSON`, validating a `uri` field nothing had populated yet. `Bind*` now only decodes; a `binding` tag means nothing to `httpx`. Validation belongs above the transport — `protoc-gen-sphere` emits `protovalidate.Validate(&in)` — and a decode failure is still a 400 through `WrapBindError`.

## Removed symbols

| Removed | Instead |
| --- | --- |
| `httpx.WithJson`, `httpx.H` | `sphere/server/httpz.WithJson` |
| `httpx.AsResponseInfo` | `ResponseInfo` is part of `Context`; read `ctx.StatusCode()` |
| `httpx.ListenAndAutoShutdown` | `httpx.Start` / `httpx.Close` |
| `AdaptGinMiddleware`, `AdaptEchoMiddleware`, `AdaptFiberMiddleware`, `AdaptHertzMiddleware` | the adapter's `UseNative` |
| `httpx.FixWildcardPathIfNeed` | register the named wildcard (`/files/*name`) directly |
| `Responder.DataFromReader` with `size int` | `size int64` |

The anonymous wildcard `/files/*` is now rejected at registration on every adapter with httpx's own error; only the named form (`/files/*name`) is accepted, and its result must not be passed to `Handle`.

## Errors no longer leak raw text

`httpx.ParseError` no longer falls back to `err.Error()`: an error carrying no `httpx.MessageError` yields an empty message, and rendering substitutes the generic status text. That closes the driver/SQL/panic-text leak at the source, so the old filter in `AbortWithJsonError` (which dropped a parser message equal to `err.Error()`) is gone.

The consequence for custom parsers: a message returned by `httpz.SetDefaultErrorParser` is now authoritative and reaches the client verbatim. Audit any parser for errors it does not classify and return an empty message for those.

## What changed in sphere v0.0.6

- Middleware constructors return the composed form (see above).
- `fileserver.RegisterFileDownloader` registers `/*filename` directly; the `FixWildcardPathIfNeed` fix-then-register dance is both redundant and now wrong.
- `httpz.EndpointsToMatches` indexes only the path the caller registered; code that looked up the old anonymous spelling (`/files/*`) gets nothing back.
- `ratelimiter.NewRateLimiter` re-reads the cache inside the singleflight, so a request can no longer mint a second limiter (and a fresh full burst) after a concurrent flight's write.
- On `stdx`, `ClientIP` uses the direct peer address and ignores `X-Forwarded-For` / `X-Real-IP` unless `stdx.WithTrustedProxies` is set. Moving from `ginx` or `hertzx` (which trusted every peer by default before httpx v0.1.0) to `stdx` therefore tightens rate limiting; behind a real proxy without trusted proxies configured, every request shares one bucket.

New in v0.0.6, not migration work: eager-commit SSE streams (`httpz.WithSSEEagerCommit`), `log/logbuffer`, `server/middleware/logger`, and `task.NewFunc`. See [Logging](/docs/guides/logging), [Infrastructure](/docs/guides/infrastructure), and [Server Streaming](/docs/guides/server-streaming).

## Templates and stdx

Official templates (`sphere-layout`, `sphere-simple-layout`, `sphere-orm-layout`, `sphere-telegram-layout`) already apply every change above — including `idgenerator.InitFromEnv`, the `httpz.ParseError` fallback and the engine-level body cap. Existing projects created from older templates still need this page. A template registers its engine like this:

```go
engine := stdx.New(
    stdx.WithServer(httpServer),
    stdx.WithErrorHandler(httpz.AbortWithJsonError),
)
if err := stack.Apply(engine, stack.WithLogger(lg)); err != nil { // request ID, access log, recovery
    return err
}
```

## sphere v0.0.7

`sphere` v0.0.7 was released on 2026-10-08 with `httpx` v0.0.6. Most of its breaking changes compile cleanly and only change runtime behaviour. The authoritative list is the v0.0.7 section of `sphere/CHANGELOG.md`.

| Change | What to write instead |
| --- | --- |
| Importing `core/boot` no longer sets `time.Local` / `TZ` to `Asia/Shanghai`; without a call the process runs in the host zone (UTC in most images), which shifts log timestamps and cron/asynq schedules with an empty `Timezone`. | Call `boot.InitTimezone(boot.DefaultTimezone)` first thing in `main`. |
| `idgenerator` no longer reads `WORKER_ID` in package init; the first `NextId` does, and a malformed value panics there instead of at startup. | Call `idgenerator.InitFromEnv()` (or `idgenerator.Init(workerID)`) in `main` and fail on its error. |
| `boot.WithLoggerInit` is removed. | `boot.WithLoggerBackend(zapx.NewBackend(conf.Log, ...))` — see [Logging](/docs/guides/logging). |
| `storageerr.ErrNotFound`, `ErrDestExists`, `ErrFileNameInvalid` no longer carry an HTTP status. The default parser `httpz.ParseError` maps them to 404/400, but a custom parser that falls back to `httpx.ParseError` renders them as 500. | Fall back to `httpz.ParseError` — see [Custom Error Parser](/docs/guides/http-runtime#custom-error-parser). |
| `jwtauth.ParseToken` rejects tokens without `exp` (`jwt.ErrTokenRequiredClaimMissing`). | Set `ExpiresAt` on custom claims; `NewRBACClaims` already does. |
| `fileserver` stores upload tokens under a `sphere-upload-token:` prefix, so tokens issued before the upgrade stop working; `WithCreateFileKey` now takes `func(ctx context.Context) (string, error)` and only generates the token. | Re-issue pending upload tokens; return just the token from a custom `WithCreateFileKey`. |

The protoc plugins released in this batch (`protoc-gen-sphere` v0.0.6, `protoc-gen-sphere-binding` v0.0.6, `protoc-gen-sphere-errors` v0.0.4) also change generated output:

- `protoc-gen-sphere` now fails generation instead of emitting code that silently drops values: a real `oneof` anywhere in an HTTP request message (directly or in a nested message — use proto3 `optional` fields instead), any message type (including `Timestamp`, `Duration`, and `wrapperspb.*Value`) used as a `QUERY`/`URI`/`HEADER` parameter, a `FORM` field on a method without a body (`GET`, `HEAD`, `DELETE`, `OPTIONS`), and nested or missing `body`/`response_body` paths. Validation errors are rendered as 400 instead of 500, and a `body: "*"` request whose message has no JSON fields no longer binds a body. See [protoc-gen-sphere](/docs/components/protoc-gen-sphere).
- `protoc-gen-sphere-errors` defaults `new_errors_func` to `github.com/go-sphere/errors/sphere/errors;NewError`, so generated errors no longer import `httpx` and the project needs `errors` v0.0.3 or newer. Set `new_errors_func=github.com/go-sphere/httpx;NewError` to keep the old constructor. See [protoc-gen-sphere-errors](/docs/components/protoc-gen-sphere-errors).
- `protoc-gen-sphere-binding` no longer applies a message's `default_location` to its oneof members; they stay in the JSON body unless the oneof sets `default_oneof_location`. It also rejects all message types (including `Timestamp`, `Duration`, and `wrapperspb.*Value`) on `QUERY`/`URI`/`HEADER`. See [protoc-gen-sphere-binding](/docs/components/protoc-gen-sphere-binding#oneof-support).

## httpx v0.0.6

`httpx` v0.0.6 (with the adapter tags `ginx/v0.0.6`, `fiberx/v0.0.6`, `echox/v0.0.6`, `hertzx/v0.0.6`, `stdx/v0.0.6`) is breaking for `fiberx` and for third-party adapters:

| Change | What to write instead |
| --- | --- |
| A `fiberx` engine built by the adapter now routes like `stdx`: case sensitive, strict about a trailing slash, and a GET route no longer answers HEAD (`Allow` no longer lists it). | An app passed through `WithEngine` keeps its own settings; otherwise fix the routes or links that relied on the loose matching. |
| `fiberx` route precedence no longer depends on registration order: `/users/new` beats `/users/:id`, and a parameter beats a wildcard. A route that would have to move across a native middleware whose path could match it panics at registration. | Register the native middleware before the routes it wraps, as before. |
| Third-party adapters run through `httpxtest` must meet the new cases: `BodyLimit` requires wiring `Options.MaxBodySize` to your own limit; the routing, `File` and `Redirect` cases pin the behaviour below. `Caps.RawPathRouting` declares an engine that matches the still-encoded path. | Implement body-limit and `File` support, then run `httpxtest`. |
| `File` serves regular files only: a missing path or a directory writes nothing and returns a 404 rendered by the error handler (`hertzx` no longer lists a directory, `fiberx` no longer redirects to its absolute path). | Rely on the error handler; do not serve directories. |
| `ValidRedirectCode` accepts 300, 301, 302, 303, 307 and 308 only; 304, 305 and 306 return an error and write nothing. | Use one of the accepted codes. |
| `ParseError` classifies an error carrying a `*http.MaxBytesError` as 413 instead of 500, and `WrapBindError` reports it as 413 instead of 400. | Nothing — this is what lets `WithMaxBodySize` answer 413 on every adapter. |

New in v0.0.6: `WithMaxBodySize(n)` on all five adapters, `httpx.ResponseHeaderEditor` / `httpx.AsResponseHeaderEditor`, and `httpx.CheckServeFile` / `httpx.ServeFile`.

## sphere v0.0.8

`sphere` v0.0.8 was released on 2026-11-19 with `httpx` v0.0.7. The authoritative list is the v0.0.8 section of `sphere/CHANGELOG.md`.

| Change | What to do |
| --- | --- |
| `logbuffer`: `Entry.Attrs` snapshots non-scalar, non-time, non-error values as `json.RawMessage` (or text when unencodable) instead of holding live caller maps/slices/structs. | Update code that type-asserted maps, slices, or structs in `Entry.Attrs` to decode the raw JSON. |
| `urlhandler.NewHandler` requires an absolute `http` or `https` base with a host (`qiniu` with empty/relative `PublicBase` and `fileserver` with relative `GetBase` fail at construction). | Configure an absolute `http://` or `https://` base URL. From v0.1.0 `fileserver` accepts a path such as `/files` again. |
| `s3.GenerateUploadAuth` signs a `Content-Type` derived from the file extension into the presigned PUT and returns it in `UploadAuthorization.Headers` (`application/octet-stream` for active content or unknown extensions). | Send the headers returned in `UploadAuthorization.Headers` with the PUT request or S3 returns 403. |
| Removed unused exported identifiers: `cache.IsZero`, `log.Field`, `cache/redis.ErrorType`, `mq/memory.ErrNoMessage`, and `captcha.VerificationStorage`. | Replace `log.Field` with `log.Attr` (or `slog.Attr`) and remove any references to the other removed symbols. |
| `qiniu` makes every SDK call (region query, upload, management, download) over https instead of the SDK's plaintext default. | If your hosts are reachable only over http, set an explicit `http://` UC host with the SDK's `SetUcHosts`. |
| `reverseproxy.WithSaveTimeout` is an idle timeout: it restarts whenever body bytes reach the cache, and on expiry it also closes the cache body queue so a save blocked in a driver that ignores its context (local storage) is released. | Nothing; a slow but steady download is now cached instead of cut off. |
| `jwtauth.ParseToken` keeps `int64`/`uint64` IDs above 2^53 exact for pointer claims such as `*RBACClaims[int64]`, and rejects a payload with bytes after the JSON object for both pointer and value claims. | Nothing for value claims. Tokens with a trailing-garbage payload were never valid for value claims. |
| `scheduler/asynq` `Stop` returns the error of a panicking teardown step instead of reporting a clean drain, and stops the server's processor before cron shutdown. | Treat a non-nil `Stop` error as "not drained": do not close the shared Redis client. See [Infrastructure](/docs/guides/infrastructure). |
| `httpz.WithSSE`: a `send` made after the producer function returned blocks until teardown and returns the cancellation cause; a failure before the first frame is written cancels the producer. | Do not call `send` from goroutines that outlive the producer function. |
| `logbuffer` stores error attrs, including preset ones, as their message; `log.*Context` helpers add attrs from `ContextWithAttrs`. | Nothing; JSON entries show error text instead of `{}`. |
| `logger.Log` records the status `httpz.ErrorStatus` resolves, so the engine must install `httpz.AbortWithJsonError` (templates already do). | Install it via `stdx.WithErrorHandler`. |
| The messages of the `authorizer` errors are English: a request without a token answers `authentication credentials not provided` instead of `没有提供有效的认证信息`. | Clients that show the message of a 401 or 403 to users, and tests that compare it. For other text, match `authorizer.TokenNotFoundError`, `NeedLoginError`, `PermissionError` and `MissingUIDError` with `errors.Is` in a custom error parser. |
| `httpz.ParseError` maps `context.DeadlineExceeded` to 504. | Custom parsers must fall back to `httpz.ParseError`. |

New and opt-in: `stack.Apply` (engine-level Tracing, Metrics, RequestID, access Log, Recovery in a fixed order), `ops.NewServer` (`/healthz` and optional pprof on a separate listener) and the OpenTelemetry `telemetry` middleware.

## Related

- [HTTP Runtime](/docs/guides/http-runtime) — the current middleware, `ClientIP`, and adapter contracts
- [Customizing the Stack](/docs/guides/customizing-stack)
- [Infrastructure](/docs/guides/infrastructure) — TTL, storage, and task lifecycle behavior
