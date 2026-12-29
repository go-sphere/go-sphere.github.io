---
title: Customizing the Stack
weight: 43
---

Sphere templates ship with a complete default stack, but the framework is not defined by that stack. You can replace parts of the template as long as the project keeps the same contracts: proto files remain the API source of truth, generated code stays regenerable, handwritten service logic stays outside generated outputs, and the Makefile remains the workflow entrypoint.

## What Is Safe To Replace

### HTTP Router

The default generated HTTP code targets `httpx`. Official templates wrap plain net/http through `stdx`, the only supported adapter. Adapters for Gin, Fiber, Echo, and Hertz are in [`x`](https://github.com/go-sphere/x), without maintenance promises. When replacing the router, preserve:

- generated service interfaces;
- request binding semantics from `sphere.binding`;
- response envelope behavior expected by your API;
- middleware order and error handling conventions.

### Persistence Layer

The default layout uses Ent. `sphere-orm-layout` uses [protent](https://github.com/go-sphere/protent), whose tables are proto messages.

When replacing persistence, update:

- `make gen/db`;
- any project-local generators under `cmd/tools/**`;
- repository or DAO packages under `internal/pkg/**`;
- service implementations that currently depend on Ent types.

The API contracts in `proto/**` do not need to depend on the ORM.

### Dependency Injection

Official templates use [Silk](https://github.com/wireinject/silk), a lightweight drop-in alternative to Google Wire that reads the same directives and generates `wire_gen.go`. It is a default choice, not a requirement: you can replace it with Wire, manual constructors, or another composition approach.

If you replace Silk, update:

- `make gen/wire` (and `SILK_VERSION` in `codegen.versions`);
- application bootstrapping under `cmd/app`;
- provider sets or constructor packages under `internal/**`.

### Documentation and Clients

Swagger/OpenAPI generation is a template feature. You can keep it, replace it, or add another OpenAPI pipeline. Clients belong to the frontend that uses them, which generates them from the Swagger files.

The important part is that API documentation can be regenerated from the same source contracts.

### Deployment

Sphere does not own deployment orchestration. Templates can provide Docker targets, Compose files, or deployment scripts, but production deployment should stay in your CI/CD platform, Kubernetes tooling, or infrastructure workflow. [MariaDB and Loki with Compose](/docs/guides/compose-examples) has examples for services beside the application.

## Keep These Contracts Stable

- `proto/**` remains the contract source.
- `buf.yaml` and `buf.gen.yaml` describe proto dependencies and generation.
- generated directories can be removed and recreated.
- handwritten service logic remains outside generated code.
- `make init`, `make gen/*`, `make run`, `make build`, `make fmt`, and `make lint` stay discoverable.

If a customization keeps those contracts intact, it is aligned with Sphere's design.

See [HTTP Runtime](/docs/guides/http-runtime) for adapter wiring.
