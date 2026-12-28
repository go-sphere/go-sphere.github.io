---
title: Quick Start
weight: 11
---

Sphere is a thin integration layer for Protobuf-first Go services. It gives you a project template, code generation contracts, and common adapters while leaving day-to-day work to familiar tools such as `make`, `go`, `buf`, Docker, [Silk](https://github.com/wireinject/silk) (a lightweight alternative to Wire), and Swag.

What you build:
- Define entities with Ent and APIs with Protobuf
- Generate Go handlers, Swagger, error types, and client SDKs
- Compose services with `httpx` (net/http `stdx` adapter by default) + Silk (Wire-compatible DI); run and build through the project Makefile

## Prerequisites

- Go 1.27+
- Docker + Docker Compose  (Optional)
- Node.js 24+ and pnpm (only for the admin dashboard)

## Install Tooling

**Install CLI:**
```bash
go install github.com/go-sphere/sphere-cli@latest
```

**Verify Installation:**
```bash
sphere-cli --version || sphere-cli -h
```

You do not install the protoc plugins, Buf, Silk or Swag yourself: `sphere-cli create` runs `make init` in the new project, which installs the versions the project is pinned to with `go install`.

## Create Your First Project

### 1. Create and Run It

```bash
# Replace 'myproject' and the Go module path with your own
sphere-cli create --name myproject --module github.com/yourusername/myproject
cd myproject
make run
```

This generates a project based on [`sphere-layout`](https://github.com/go-sphere/sphere-layout), installs its tools, generates its code, writes a `config.json` with random secrets, and commits the result. With `--no-deps` it only copies the files: run `make init` yourself then. The generated `.sphere/layout.lock.json` records the exact upstream commit for later template updates. From here on the Makefile is the main entry point.

The dashboard API listens on port 8800, the public API on 8899. The first start creates the dashboard user `admin`; its random password is `dash.seed_user.password` in `config.json`. Log in to see that it works:

```bash
PASSWORD=$(jq -r .dash.seed_user.password config.json)
TOKEN=$(curl -s localhost:8800/api/auth/login -H 'Content-Type: application/json' \
  -d "{\"username\":\"admin\",\"password\":\"$PASSWORD\"}" | jq -r .data.access_token)
curl -s localhost:8800/api/admin/list -H "Authorization: Bearer $TOKEN"
```

The rest of this page adds an entity, `Note`, with a CRUD API for the dashboard. The template has a complete example of the same shape: search for `KeyValueStore`.

### 2. Define the Database Schema (Ent)

Create `internal/pkg/database/schema/note.go`:

```go
package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	entproto "github.com/go-sphere/entc-extensions/entproto/annotation"
)

type Note struct {
	ent.Schema
}

func (Note) Fields() []ent.Field {
	times := DefaultTimeProtoFields([2]int{4, 5})
	return []ent.Field{
		field.Int64("id").Annotations(entproto.Field(1)),
		field.String("title").Annotations(entproto.Field(2)).NotEmpty(),
		field.String("content").Annotations(entproto.Field(3)).Default(""),
		times[0], times[1],
	}
}

func (Note) Annotations() []schema.Annotation {
	return []schema.Annotation{entproto.Message()}
}
```

The `entproto` annotations also make it a Protobuf message: `entproto.Field` is the field number, which must not change once clients use it.

Generate the Ent client, and the message `entpb.Note` in `proto/entpb/entpb.proto`:

```bash
make gen/db
```

### 3. Define the API (Protobuf)

Let the CLI write a service with list, create, update, get and delete, then generate the Go code:

```bash
sphere-cli service proto --name note --out proto/dash/v1/note.proto
make gen/proto
```

The file is yours from now on: rename routes, remove methods, or replace `entpb.Note` with messages of your own. See [API Definitions](/docs/guides/api-definitions).

### 4. Map the Entity

Two files connect the Ent entity to its message. In `cmd/tools/gen/entcrud/main.go`, import `internal/pkg/database/ent/note` and add an entry beside the others. It generates `entbind.CreateNote` and `entbind.UpdateOneNote`, which copy a request into Ent:

```go
		conf.NewEntity(
			ent.Note{},
			entpb.Note{},
			[]any{ent.NoteCreate{}, ent.NoteUpdateOne{}},
			conf.WithIgnoreFields(note.FieldCreatedAt, note.FieldUpdatedAt),
		),
```

```bash
make gen/proto
```

In `internal/pkg/render/entpb.go`, add what clients get to see. Clear secrets here, as the method `Admin` does with the password:

```go
func (r *Render) Note(value *ent.Note) *entpb.Note {
	val, _ := entmap.ToProtoNote(value)
	return val
}
```

### 5. Implement the Service

```bash
sphere-cli service golang --name note --out internal/service/dash/note.go
go build ./...
```

This is a plain starting point; put your rules here, or in `internal/biz/` when they grow. An update writes every field of the message, so a field the client leaves out is cleared.

### 6. Add the Route

A dashboard service needs a permission. Add it in `internal/service/dash/service.go`, as a constant and in `Permissions()`, or the login does not report it to clients:

```go
	PermissionNotes     = "notes"
```

```go
	return []string{PermissionAdmins, PermissionLogs, PermissionSystem, PermissionKeyValues, PermissionNotes}
```

Then register the service in `internal/server/dash/web.go`, next to the other management services:

```go
	dashv1.RegisterNoteServiceHTTPServer(needAuthRoute.Group("/", w.withPermission(dash.PermissionNotes)), w.service)
```

The roles `all` and `admin` have every permission. `Service` already exists, so nothing changes in the dependency injection; run `make gen/wire` when you add a constructor or change its parameters.

### 7. Generate the Docs and Try It

```bash
make gen/docs           # Swagger files, for the frontend and for the Swagger UI
make codegen-baseline   # records the new files in api/ for make codegen-check
make test
make run
```

Log in as in step 1, then:

```bash
curl -s localhost:8800/api/note/create -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"note":{"title":"First","content":"Hello"}}'
curl -s localhost:8800/api/note/list -H "Authorization: Bearer $TOKEN"
```

```json
{"success":true,"data":{"notes":[{"id":1,"title":"First","content":"Hello","created_at":1798425291,"updated_at":1798425291}],"total_size":1,"total_page":1}}
```

`make run/swag` serves the Swagger UI on port 9999.

### 8. Add a Frontend (Optional)

A Go project contains no TypeScript. A frontend generates its own client from the Swagger files that `make gen/docs` writes to `swagger/`, with any OpenAPI generator.

For an admin UI, clone [sphere-admin](https://github.com/go-sphere/sphere-admin) beside the project as `../sphere-admin`. It has a generator, and `SPHERE_SWAGGER` tells it where the Swagger file is:
```bash
cd ../sphere-admin
pnpm install
SPHERE_SWAGGER=../myproject/swagger/dash/Dash_swagger.json pnpm gen:api
```

A page for `Note` also needs the permission: add `notes` to `Permission` in `apps/dash/src/acl.ts`.

Keep its git history: newer versions arrive with a `git merge`, as its `docs/UPGRADING.md` explains. It also ships two skills for coding agents, one that adds a page and one that merges a newer version.

## Work With a Coding Agent (Optional)

The [skills](https://github.com/go-sphere/skills) teach a coding agent these steps and the rules of the templates. Install them in the project:

```bash
npx skills add https://github.com/go-sphere/skills
```

## Next

The [Development Workflow](/docs/getting-started/workflow) has the steps above as a checklist.

The CLI is only used at project boundaries. It creates a project, lists templates, and can generate small service skeletons. It does not replace the Makefile, Buf, Go commands, Docker, or deployment tooling.
