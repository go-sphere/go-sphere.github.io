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

> **Note**: You don't need to manually install protoc plugins. After creating a project, run `make init` to automatically install all required dependencies including protoc plugins.

## Create Your First Project

### 1. Bootstrap Project

```bash
# Create a new project using the template
# Replace 'myproject' with your project name and update the Go module path
sphere-cli create --name myproject --module github.com/yourusername/myproject
cd myproject
```

This generates a project based on [`sphere-layout`](https://github.com/go-sphere/sphere-layout). The generated `.sphere/layout.lock.json` records the exact upstream commit for future AI-assisted template synchronization. From this point on, the Makefile is the main workflow entrypoint.

Initialize project dependencies and generated artifacts:

```bash
make init
```

`make init` also writes `config.json` when that file is missing, so `make run` has a config to load.

### 2. Define Database Schema (Ent)

Create your database entities in `internal/pkg/database/schema/`. For example, create `internal/pkg/database/schema/user.go`:

```go
package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// User holds the schema definition for the User entity.
type User struct {
	ent.Schema
}

// Fields of the User.
func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").NotEmpty(),
		field.String("email").Unique(),
		field.Int("age").Positive(),
	}
}
```

Generate the database code:
```bash
make gen/db
```

### 3. Define API Contracts (Protobuf)

Define shared messages in `proto/shared/v1/user.proto`:

```protobuf
syntax = "proto3";

package shared.v1;

message User {
  int64 id = 1;
  string name = 2;
  string email = 3;
  int32 age = 4;
}
```

Define your service API in `proto/api/v1/user.proto`:

```protobuf
syntax = "proto3";

package api.v1;

import "buf/validate/validate.proto";
import "google/api/annotations.proto";
import "sphere/binding/binding.proto";
import "shared/v1/user.proto";

service UserService {
  rpc GetUser(GetUserRequest) returns (shared.v1.User) {
    option (google.api.http) = {
      get: "/v1/users/{id}"
    };
  }
  
  rpc CreateUser(CreateUserRequest) returns (shared.v1.User) {
    option (google.api.http) = {
      post: "/v1/users"
      body: "*"
    };
  }
}

message GetUserRequest {
  int64 id = 1 [
    (sphere.binding.location) = BINDING_LOCATION_URI,
    (buf.validate.field).int64.gt = 0
  ];
}

message CreateUserRequest {
  string name = 1 [(buf.validate.field).required = true];
  string email = 2 [(buf.validate.field).required = true];
  int32 age = 3 [(buf.validate.field).int32.gt = 0];
}
```

### 4. Generate Code

Generate Go handlers, routers, and documentation:
```bash
make gen/proto
make gen/docs
```

### 5. Implement Business Logic

Implement service methods in `internal/service/**` using generated interfaces and your Ent client. Keep logic simple in the service layer.

### 6. Wire and Run

Generate dependency injection wiring with Silk (a lightweight alternative to Wire):
```bash
make gen/wire
```

Start the server:
```bash
make run
```

Serve Swagger UI:
```bash
make run/swag
```

### 7. Add a Frontend (Optional)

A Go project contains no TypeScript. A frontend generates its own client from the Swagger files that `make gen/docs` writes to `swagger/`, with any OpenAPI generator.

For an admin UI, clone [sphere-dashboard](https://github.com/go-sphere/sphere-dashboard) beside the project as `../sphere-dashboard`. It has a generator, and `SPHERE_SWAGGER` tells it where the Swagger file is:
```bash
cd ../sphere-dashboard
pnpm install
SPHERE_SWAGGER=../my-project/swagger/dash/Dash_swagger.json pnpm gen:api
```

Keep its git history: newer versions arrive with a `git merge`, as its `docs/UPGRADING.md` explains. It also ships two skills for coding agents, one that adds a page and one that merges a newer version.

## Development Workflow

1. **Model and Storage**: Define Ent schemas → `make gen/db`
2. **API Contract**: Create `.proto` files → `make gen/proto` → `make gen/docs`  
3. **Business Logic**: Implement service methods in `internal/service/**`
4. **Wire and Run**: `make gen/wire` → `make run`
5. **Frontend**: regenerate its client from `swagger/`, in `sphere-dashboard` with `pnpm gen:api`

The CLI is only used at project boundaries. It creates a project, lists templates, and can generate small service skeletons. It does not replace the Makefile, Buf, Go commands, Docker, or deployment tooling.
