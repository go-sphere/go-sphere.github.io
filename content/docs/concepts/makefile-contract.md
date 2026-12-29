---
title: Makefile Contract
weight: 22
---

Sphere Go repositories use `make` as the day-to-day workflow entrypoint. The CLI creates a project; the project Makefile additionally owns local development, generation, running, and build commands.

This keeps Sphere aligned with common Go practices and leaves each tool visible.

## Standard Targets

All Go repositories provide the dependency, formatting, test, lint, and check targets below. Official templates keep the additional project targets stable where the capability exists:

| Target | Purpose |
| --- | --- |
| `make deps-update` | Update direct Go dependencies and tidy every module in the repository. |
| `make tidy` | Tidy every Go module without upgrading dependencies. |
| `make fmt` | Format Go, Protobuf, and import layout. |
| `make test` | Run the repository's complete test workflow. |
| `make lint` | Run non-mutating format, Go, Buf, and linter checks. |
| `make check` | Verify dependencies, lint, and run tests. |
| `make init` | Download modules, install required local tools, generate artifacts, and write `config.json` if it is missing. |
| `make install` | Install local development tools such as Buf, Silk (lightweight Wire alternative), Swag, protoc plugins, and linters. |
| `make gen/conf` | Generate example configuration (`config_gen.json`) and write `config.json` if it is missing. |
| `make gen/db` | Generate persistence code for the template's selected ORM. |
| `make gen/deps` | Refresh Buf dependencies (`buf dep update` and `buf dep prune`) in `buf.lock`. |
| `make gen/proto` | Run Protobuf generation and Sphere protoc plugins. |
| `make gen/docs` | Generate Swagger/OpenAPI documentation. A frontend generates its own client from it. |
| `make gen/wire` | Generate dependency injection wiring with Silk (Wire-compatible). |
| `make gen/all` | Clean and regenerate the full generated surface. |
| `make build/assets` | Build the dashboard in `DASH_DIR` and copy it into `assets/dash` (layouts with a dashboard API). `make build GO_TAGS=embed_dash` then embeds it in the binary. |
| `make codegen-check` | Compare generated `api/**` files against the tracked `codegen.sha256` baseline (layouts with `codegen.sha256`). |
| `make codegen-baseline` | Record current generated `api/**` digests in `codegen.sha256` (layouts with `codegen.sha256`). |
| `make codegen-verify` | Regenerate `api/**` with pinned plugin versions, run `api` tests, verify idempotency, and check `codegen.sha256` (layouts with `codegen.sha256`). |
| `make run` | Run the application locally. |
| `make run/race` | Run locally with the race detector. Requires cgo; not the default `run` target. |
| `make run/swag` | Serve generated Swagger UI when available. |
| `make build` | Build a binary for the current platform. |
| `make build/docker` | Build a Docker image when the template provides Docker support. |
| `make build/docker-prebuilt` | Build a Docker image from a binary cross-compiled on the host, without generating code. |
| `make build/multi-docker` | Build an image for amd64 and arm64 and push it to `DOCKER_IMAGE`, which has to name a registry or an account. |
| `make clean` | Remove generated artifacts and build outputs. |

Templates can add more targets, but these names should not change without a migration note.

In the official templates, the targets that all of them share are in `scripts/make/*.mk`, and the `Makefile` includes them. Keep targets of your project in the `Makefile`, so that a template update can replace the shared files. To change a default, such as the image name, set the variable above the include lines:

```make
DOCKER_IMAGE := registry.example.com/my-app:$(shell git rev-parse --short HEAD)

include scripts/make/common.mk
```

## Tool Ownership

The Makefile should call mature tools directly:

- `go` for modules, tests, builds, and local execution;
- `buf` for proto dependency and generation workflows;
- `silk` ([`wireinject/silk`](https://github.com/wireinject/silk), a lightweight alternative to Wire) for dependency injection generation;
- `swag` for Swagger documentation generation;
- `docker` or `docker buildx` for image builds;
- project-local Go tools under `cmd/tools/**` for template-specific generation.

Sphere CLI should not duplicate these responsibilities.

## Generated Code Boundaries

Generated outputs should be easy to clean and regenerate. In the default layout, this includes:

- `api/**`;
- `swagger/**`;
- generated Ent packages;
- Silk (`wire_gen.go`) output;
- generated conversion, mapping, binding, and CRUD helpers.

Handwritten code should live outside generated paths, especially in:

- `proto/**` for API contracts;
- `internal/service/**` for generated interface implementations;
- `internal/biz/**` for business logic;
- `internal/pkg/**` for project infrastructure and adapters.

The Makefile is the place where these ownership rules become repeatable.
