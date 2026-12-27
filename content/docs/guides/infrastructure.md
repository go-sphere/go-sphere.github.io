---
title: Cache, Storage, Boot
weight: 46
---

Sphere ships small interfaces and default adapters for cache, object storage, and process lifecycle; messaging, scheduling, and search are separate modules in `x`. All of them are optional. Generated HTTP code does not depend on them.

## Boot and tasks

Everything long-running implements `core/task.Task` (`Identifier`, `Start`, `Stop`). `boot.Run` wraps a `task.Group` with OS signals, hooks, and a shutdown deadline.

```go
err := boot.Run(conf, func(c *Conf) (*boot.Application, error) {
    return boot.NewApplication(httpTask, consumerTask), nil
}, boot.WithLoggerBackend(backend))
```

- Default `WithShutdownTimeout` is 10s; non-positive means no limit. The before-stop hooks get this long, and then `Stop` gets it again.
- Shutdown goes stage by stage, last stage first: each task's `Stop` is called, then `Start`'s context is cancelled, then `Start` has to return. A `Stop` must not wait for a `Start` that only watches its context.
- A task that fails shuts the application down the same way a signal does, before-stop hooks included.
- Members of a plain `NewApplication` stop concurrently. Use `NewStagedApplication` when one task's `Stop` tears down something another task still uses (last stage stops first).
- Close injector-owned clients (`sql.DB`, Redis) in `AddAfterStop` or in the Silk injector cleanup after `Run` returns.
- Constructors such as `infra/redis.NewClient` do not ping. Add `AddBeforeStart` if startup must fail when the backend is down.
- `task.NewFunc(id, onStart, onStop)` builds a `task.Task` from callbacks for one-off jobs, instead of a dedicated type. A nil callback is a no-op, `Stop` runs `onStop` on every call (make it idempotent), and it does not cancel `Start`'s context — the group does.

### Periodic jobs

A job that runs at a fixed interval is a loop over a ticker:

```go
cleanup := task.NewFunc("cleanup", func(ctx context.Context) error {
    ticker := time.NewTicker(time.Hour)
    defer ticker.Stop()
    for {
        select {
        case <-ctx.Done():
            return nil
        case <-ticker.C:
            if err := removeExpired(ctx); err != nil {
                log.ErrorContext(ctx, "cleanup failed", log.Err(err))
            }
        }
    }
}, nil)
```

- Log the error of a run and go on. Returning it stops the whole application.
- `Start` blocks here, so put the job in the last stage of `NewStagedApplication`, next to the servers.
- Runs never overlap, and a run in progress sees its context cancelled at shutdown.
- Every replica runs the job. For cron expressions, or a job that must run once across replicas, see [Scheduler and MQ](#scheduler-and-mq).

### Background queues

To answer a request before slow work is done, hand the work to a consumer task through a channel:

```go
type Mailer struct {
    jobs chan Mail // make(chan Mail, 100)
}

// Enqueue is called by services. It waits while the queue is full.
func (m *Mailer) Enqueue(ctx context.Context, mail Mail) error {
    select {
    case m.jobs <- mail:
        return nil
    case <-ctx.Done():
        return ctx.Err()
    }
}

func (m *Mailer) Identifier() string { return "mailer" }

func (m *Mailer) Start(ctx context.Context) error {
    for {
        select {
        case <-ctx.Done():
            return nil
        case mail := <-m.jobs:
            if err := send(ctx, mail); err != nil {
                log.ErrorContext(ctx, "send mail", log.Err(err))
            }
        }
    }
}

func (m *Mailer) Stop(context.Context) error { return nil }
```

Register it in the last stage too. `Stop` has nothing to do, because the application cancels `Start`'s context; a `Stop` that waited for the loop would [block the shutdown](/docs/guides/upgrading#a-stop-that-waits-for-starts-context). Jobs still in the channel are lost when the process ends. Work that must survive a restart needs a durable queue, such as `scheduler/asynq`, or a table in your database.

## Cache

`cache.Cache[S]` is CRUD + batch + TTL + `Close`. Drivers: `memory` (ristretto), `mcache`, `redis`, `badgerdb`, `nocache`. `nscache` prefixes keys so several logical caches can share one backend.

TTL contract:

- `expiration > 0` — expires after that duration
- `expiration == 0` — never expires, and **clears** any existing TTL
- `expiration < 0` — `cache.ErrInvalidTTL`, no write

A constructor that opens a client/DB closes it; a constructor that receives one does not. `CodecCache` / `NSCache` `Close` is a no-op.

`DelAll` clears the whole process cache on `memory` and `mcache`, and only its namespace on `nscache`. `redis` returns `cache.ErrNotSupported`: wrap it in `nscache`, or call `FlushDB` to clear the selected database on purpose.

## Storage

Drivers: `local`, `s3`, `qiniu`, `kvcache`. `fileserver` is an HTTP adapter with one-time upload tokens stored under `sphere-upload-token:` in its injected `cache.ByteCache`, not an S3 driver. Its `PutBase` and `GetBase` are absolute http(s) URLs, or paths such as `/files` when pages load them from the same origin.

Every driver runs `storage.NormalizeKey` first. Persist the key `UploadFile` returns. `DeleteFile` succeeds when the object is already gone. Downloads are served as attachments by default, and need no token: anyone who knows a key can read the object. Put middleware on the route, or keep private objects elsewhere, if that is not acceptable.

`server/service/file.NewLocalFileService` pairs `local` storage with an in-memory `memory.NewByteCache()`, which only works for a single replica (tokens issued by one instance are unknown to another). For multi-replica deployments, pass a shared `cache/redis` cache and shared storage (`s3` or `qiniu`) to `fileserver.NewCDNAdapter`.

## Scheduler and MQ

Both live in `github.com/go-sphere/x`, outside `sphere`, as the modules `x/mq` and `x/scheduler`. Their APIs may still change, and they have no tags: `go get` records a commit.

`scheduler/cron` and `scheduler/asynq` implement `task.Task`. `Start` blocks until `Stop` or the end of its context and does **not** drain; `Stop` is the cleanup half. For `scheduler/asynq`, `Stop` stops the server's processor first (no new tasks are pulled), then shuts cron down, then drains the server. A panic in any of those steps is returned from `Stop` (the remaining steps still run) and leaves the scheduler unclosed, so treat the injected Redis client as still in use. If the `Stop` context expires first, the drain continues in the background: close the Redis client only after `Stop` returns nil or `Close` returns. Periodic jobs are not coordinated across processes — run one replica, or make handlers idempotent.

`mq` provides `Queue` and `PubSub` (plus the combined `MessageQueue`) with `memory` and `redis` drivers. `PubSub` implements `task.Task`: `Stop(ctx)` requests shutdown and waits for in-flight subscription handlers to return (or `ctx` to expire). `MessageQueue.Close` closes the `Queue` (`redis` `Queue.Close` is a no-op) and calls `RequestStop()`, which signals stop without waiting for running handlers — use `Stop(ctx)` (or register it in `boot.NewApplication`) when you need graceful handler drain. On the Redis driver, neither `Stop` nor `Close` closes the injected Redis client.

## Search

The `github.com/go-sphere/x/search` module (outside `sphere`) provides `search`, a typed `search.Searcher[T]` interface (`Index`, `Delete`, `Search`), backed by `search/meilisearch`. `Params.Filter` is passed through verbatim in Meilisearch filter syntax, and `Result.Total` is an estimate (`EstimatedTotalHits`, clamped by `pagination.maxTotalHits`, `1000` by default) — paginate until a page returns fewer hits than requested rather than relying on `Total`.

## Related

- [Customizing the Stack](/docs/guides/customizing-stack)
- [Logging](/docs/guides/logging)
