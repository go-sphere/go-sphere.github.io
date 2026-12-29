---
title: Template Changes
weight: 47
---

What changed in the official templates, for a project that merges a newer template revision. Newest first. The libraries have their own page, [Upgrading](/docs/guides/upgrading), and what is worth porting without a merge is in [Fixes to Port by Hand](/docs/guides/template-fixes).

Each entry names the templates it concerns: **standard** (`sphere-layout`), **telegram**, **orm** and **simple**. The merge itself is described in `docs/LAYOUT_CONTRACT.md` of your project; the skill `sphere-sync` follows it. Run `make gen/all` and `make check` afterwards.

## Make Files, Docker and Deployment

All templates:

- The targets that all templates share moved to `scripts/make/*.mk`. The `Makefile` includes them and keeps the targets that depend on the project. Names of the targets are the same. When you merge this, keep your own targets in the `Makefile`, and set changed variables above its include lines.
- `cmd/app/Dockerfile` builds for the architecture that was asked for. It always compiled for amd64 before, so an arm64 image held a program that an arm64 server cannot run. If you build on an ARM machine for an amd64 server, say so now: `make build/docker DOCKER_ARCH=amd64`. The file needs BuildKit, the default since Docker 23.
- `DOCKER_IMAGE` is `PROJECT:VERSION` by default, without a registry. `make build/multi-docker` pushes, so it stops until you set the variable to a name with a registry or an account.
- `make build/docker-prebuilt` is new: it packages a binary that was cross-compiled on the host.
- CI caches the tools of `codegen.versions`.

Standard and telegram:

- `devops/deploy/deploy.sh` is now `devops/deploy/systemd/deploy.sh`, beside two modes that use Docker Compose. `make deploy` still uses systemd.
- `devops/mariadb` and `devops/loki` are gone. Their Compose files are in [MariaDB and Loki with Compose](/docs/guides/compose-examples).

## Silk Instead of Wire

Standard, telegram and simple:

- [Silk](https://github.com/wireinject/silk), a lightweight drop-in alternative, replaced `github.com/google/wire`: provider sets import `wire "github.com/wireinject/silk"`, `codegen.versions` pins `SILK_VERSION`, and `make gen/wire` runs `silk gen`. Existing `wire.go` and `wire_gen.go` files and `make gen/wire` stay intact.

## With sphere v0.1.0

The pinned versions are in `go.mod` and `codegen.versions`. The complete notes on the libraries are in [Upgrading](/docs/guides/upgrading#v010).

Standard, telegram and simple:

- `httpx/stdx` is a package of the `httpx` module now. Remove `github.com/go-sphere/httpx/stdx` from `go.mod` when you bump `httpx`, or the build fails with `ambiguous import`. `stdx.New` returns `*stdx.Engine`: drop assertions such as `engine.(http.Handler)`. A route that uses one parameter name twice, a group prefix included, panics at startup.
- Access log entries are Error for a 5xx and Info otherwise, and carry the handler's error as `error`. Alerts on Error-level entries no longer fire for a 401 or 404, and do fire for a 500 a handler returned.
- Shutdown stops each task first and cancels its `Start` context afterwards. A custom task whose `Stop` waits for a `Start` that only watches its context would wait until the shutdown timeout: let `Stop` end `Start` itself, or return without waiting. A task that fails now runs the same shutdown as a signal.
- String values in `config.json` can name environment variables: `"${API_JWT}"`. A variable that is not set is an error at startup, and so is a `${NAME}` you meant literally. Merge `internal/config/config.go`.

Standard and telegram:

- `local.public_base` must be an absolute http(s) URL, or a path such as `/files` when pages load files from the same origin; anything else fails at startup. An upload whose body breaks off answers 400 instead of 500.
- `POST /api/cache/reset` calls `DelAll`, which `cache/redis` now refuses with `cache.ErrNotSupported` because it cleared the whole database. A project that replaced the in-memory cache with Redis should wrap it in `cache/nscache`.
- A dashboard access token ends with its session: after a logout, a revoked session, a password change or the deletion of the admin, the next request answers 401 instead of being served for up to an hour. Roles are read from the database as well, so a demotion applies at once. Each authenticated dashboard request costs two queries by primary or unique key more. A refresh ends the old access token too: a client must retry a 401 with the new one. Merge `Authenticate` in `internal/service/dash/auth.go` and `internal/server/dash/web.go`.
- The auth cookie authenticates GET requests only. A client that sends other requests with just the cookie gets 401 and must send the `Authorization` header.
- With `auto_migrate_drop` off, SQLite keeps removed columns and indexes also when a migration has to rebuild the table; before, a renamed field lost its data. A kept `NOT NULL` column without a default becomes nullable then. Merge `internal/pkg/database/client/client.go`.
- To remove a required field, make it `Optional()` first and release that, then remove it. Otherwise its `NOT NULL` column stays, on SQLite and on MySQL, and every later insert fails.
- Password logins hash on at most half of the cores; in the standard template, registrations share that limit. A request that finds no free slot within a second gets 503, so logins from many addresses cannot stall the other endpoints. A login with an unknown name now takes as long as one with a wrong password. Merge `internal/pkg/password` and the `auth.go` of the services.

Standard only:

- A request can take an uploaded file: see File Uploads in the README. `buf.gen.yaml` needs `internal/pkg/formfile` and `proto/upload/v1/file.proto`, and both `protoc-gen-sphere` and `protoc-gen-sphere-binding` v0.1.0-rc.2.

Telegram only:

- `internal/server/dash/web.go` stops the HTTP engine before it closes the file server, so uploads that are still draining at shutdown can finish.
- `internal/server/bot/bot.go`: `Stop` does nothing. Cancelling `Start`'s context ends polling, and the Bot API `close` method it used to call fails for ten minutes after launch.
- `jsoncompressor`, which encodes callback data, writes types with a text form such as `uuid.UUID` as strings. Buttons sent before the upgrade whose data holds such a field no longer decode.

## With sphere v0.0.7

Standard, telegram and simple:

- Pinned to `sphere` v0.0.7, `httpx` and `httpx/stdx` v0.0.6 and `errors` v0.0.3, and generated `api/**` comes from `protoc-gen-sphere` v0.0.6, `-binding` v0.0.6 and `-errors` v0.0.4. Constructs for which `protoc-gen-sphere` fails since then are listed under [sphere v0.0.7](/docs/guides/upgrading#sphere-v007).
- The process-wide error parser falls back to `httpz.ParseError` instead of `httpx.ParseError`, so the storage sentinels (`ErrNotFound`, `ErrDestExists`, `ErrFileNameInvalid`) render 404 or 400 instead of 500. A project with its own parser must change the fallback the same way.
- The request body cap is `stdx.WithMaxBodySize` of the engine, not a wrapper around the server's handler: a request declaring a larger Content-Length is refused with 413 before its route runs, in-process requests are capped too, and the 413 is rendered by the error parser.

Standard and telegram:

- `cmd/app/main.go` calls `idgenerator.InitFromEnv()` after `boot.InitTimezone`, so a malformed `WORKER_ID` fails at startup again instead of panicking inside the first Ent insert. Merge `cmd/app/main.go`.

## After the Move to stdx

Standard, telegram and simple:

- `httpsrv.NewServer` registers sphere's standard engine middleware with `stack.Apply` (`server/middleware/stack`): request ID, access log, panic recovery, in that order. Every response now carries `X-Request-ID`, and access and panic log entries carry `request_id`. The ID is generated per request; see `trust_request_id` under HTTP Server Limits in the README. A browser on another origin reads the header only if `UseCORS` also sets `cors.WithExposeHeaders`.
- The access log no longer records the query string, which can carry tokens and personal data. Remove `logger.WithoutQuery()` in `internal/pkg/httpsrv` to log it again, or name the parameters to keep with `logger.WithQueryKeys`.
- `internal/pkg/httpsrv` sets read and idle timeouts, a request body cap and trusted proxies from `httpsrv.Options`, which `NewServer` takes as its last argument.
- The unused `environments` config field is removed; it had no effect, and an existing `config.json` that still carries it keeps loading.
- `.dockerignore` excludes `go.work` and `go.work.sum`, so a local workspace no longer breaks `docker build`.

Standard and telegram:

- The dashboard has a permission per service, `PermissionAdmins`, `PermissionSystem` and `PermissionKeyValues`, in place of `PermissionAdmin`; the standard template also has `PermissionLogs`. The roles in `Roles` are `RoleAll`, `RoleAdmin` and an example: `RoleViewer` in the standard template, `RoleEditor` in telegram. The names `all` and `admin` in the database stay valid and grant the same as before.
- New `AccountService` under `/api/account`. It, `AdminSessionService` and `StorageService` need a login but no permission: before, the last two needed `admin`, so now every admin can upload files.
- `make gen/dts` and `scripts/swagger-typescript-api-gen` are gone: a frontend generates its own client from `swagger/`, which `make gen/docs` writes.
- `make build/assets` expects the layout of `sphere-admin` in `DASH_DIR`. For another frontend, change that target. `GO_TAGS=embed_dash` embeds the built dashboard.
- `POST /api/auth/refresh` on the dash server answers 401 instead of 500 or 404 for a malformed or expired refresh token, or one whose session or admin is gone, so clients can send the user back to login.
- `UploadToken` answers 400 for an empty filename instead of 500.

Standard only:

- Optional readiness probe: see Readiness Probe in the README. `NewWebServer` of the dash, api and file servers takes a trailing `*ops.Probe` (nil is accepted), `NewApplication` takes the probe, and `app.Execute` accepts extra `boot.Option` values. Without `ops.address` nothing new listens.
- `POST /api/auth/login` and `/api/auth/register` on the api server are rate limited per client IP (burst 10, then one per second); a limited request gets 429.
- The embedded dash page loads Vue 3.5.43 (production build) and boltcss 1.0.1 from unpkg with Subresource Integrity, instead of unpinned versions.

## From Gin to stdx

This revision of the standard, telegram and simple templates is a breaking change: generated handlers are served by the `stdx` (net/http) engine of `httpx` v0.0.5, pinned together with `sphere` v0.0.6. The Gin adapter is gone.

- Generated `api/**` code and its error envelopes use the `httpz.*` types instead of the former `ginx.*` names.
- `internal/pkg/httpsrv` exports `NewServer`, which returns an `httpx.Engine` backed by `stdx`. Access logging, panic recovery and CORS (`httpsrv.UseCORS`) are registered on the engine, so they also cover paths no route matched.
- Standard: dashboard authentication prefers the `Authorization` header and falls back to the auth cookie written at login and refresh, for browser requests that cannot set headers. The cookie is HttpOnly, so only the server can delete it: `POST /api/auth/logout` clears it and revokes the refresh session. See Session cookie in the `AGENTS.md` of the template.
- Telegram: dashboard authentication reads the `Authorization: Bearer` header only. Login and refresh return the tokens in the response body and no cookie is written. The bot server keeps its own transport and its `telegram-bot` dependency.

Merge `internal/pkg/httpsrv/**` and `internal/server/*/web.go`; in the standard and telegram templates also the session and auth seams of the dashboard, `proto/dash/v1/auth.proto` and `internal/service/dash/auth.go`; and in the standard one the page in `assets/dash`, which now posts to `/api/auth/logout`.

The process timezone is now set explicitly: `cmd/app/main.go` calls `boot.InitTimezone(boot.DefaultTimezone)` (`Asia/Shanghai`) before startup and exits if the zone cannot be loaded. Newer sphere releases no longer set it from a package `init()`, so a project that keeps an older `main.go` runs in the host timezone after upgrading sphere. Merge `cmd/app/main.go`, then pass another IANA zone or delete the call to keep the host default.

## From sphere-bun-layout to the orm Template

`sphere-orm-layout` replaced `sphere-bun-layout`. Its last revision with Bun is commit `aba3b18822b8360fec716ec806bb123eb7915ce9` of that repository. Do not synchronize a Bun project past that commit: a merge would mix Bun code with the code of another ORM.
