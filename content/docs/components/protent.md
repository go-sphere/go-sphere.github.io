---
title: protent
weight: 36
---

[`protent`](https://github.com/go-sphere/protent) is an ORM whose schema is proto3. A table is a message with `sphere.protent` options, and queries return the message `protoc-gen-go` generates, so there is no second model and no conversion code.

It is independent of the Sphere runtime. The [`orm` template](/docs/components/sphere-cli#create) uses it; the `standard` and `telegram` templates use Ent.

## Installation

The generator must fit the runtime, so install both from the `go.mod` of the project:

```shell
go get -tool github.com/go-sphere/protent/cmd/protoc-gen-protent
```

Add the options to your `buf.yaml`, then run `buf dep update`:

```yaml
deps:
  - buf.build/go-sphere/protent
```

## Define a Table

```protobuf
syntax = "proto3";

package dbpb;

import "sphere/protent/protent.proto";

message Admin {
  option (sphere.protent.table) = {};

  int64 id = 1;
  string username = 2 [(sphere.protent.column) = {unique: true, required: true}];
  string password = 3 [(sphere.protent.column) = {sensitive: true, required: true}];
  repeated string roles = 4;
  int64 created_at = 5 [(sphere.protent.column) = {auto_time: AUTO_TIME_CREATE}];
}
```

Every field is a column:

| Field | Column |
|---|---|
| `id` | The primary key, an integer or a string. The database generates an integer |
| Number, `bool`, `string`, `bytes` | Its type. An unset field is stored as zero |
| `optional` | The same, but `NULL` when it is unset |
| Enum | A number, or a string with `enum_string` |
| `google.protobuf.Timestamp` | A time in microseconds, `NULL` when it is unset |
| `repeated`, `map`, other messages | JSON |

A string holds 255 characters unless `size` or `text` says otherwise. The most common options of a column:

| Option | Effect |
|---|---|
| `required` | A zero value is rejected before it reaches the database |
| `unique`, `immutable` | A unique index; a value that only the creation sets |
| `sensitive` | The generated `Redact` clears it |
| `auto_time`, `time_unit` | The time of the creation, or of every update |
| `default`, `default_func` | A literal, or the result of a Go function |
| `update_func` | A Go function whose result every update writes |
| `ignore` | Not a column |
| `references`, `on_delete` | See [Relations](#relations) |

[`protent.proto`](https://github.com/go-sphere/protent/blob/master/proto/sphere/protent/protent.proto) documents all of them. An invalid table fails the generation, with the file, the line, and the field of every error.

### Indexes and Checks

```protobuf
syntax = "proto3";

package blogpb;

import "sphere/protent/protent.proto";

message Author {
  option (sphere.protent.table) = {};

  int64 id = 1;
  string email = 2 [(sphere.protent.column) = {
    unique: true
    required: true
    collation: "utf8mb4_general_ci"
  }];
}

message Post {
  option (sphere.protent.table) = {
    indexes: [
      {fields: ["author_id", "created_at"], desc: ["created_at"]},
      {fields: ["created_at"], where: "deleted_at IS NULL", name: "post_live"}
    ]
    checks: [{name: "score" expr: "score BETWEEN 0 AND 5"}]
  };

  int64 id = 1;
  int64 author_id = 2 [(sphere.protent.column) = {
    required: true
    references: "blogpb.Author"
    on_delete: ON_DELETE_CASCADE
  }];
  string title = 3 [(sphere.protent.column) = {required: true}];
  string body = 4 [(sphere.protent.column) = {text: true}];
  int32 score = 5;
  int64 created_at = 6 [(sphere.protent.column) = {auto_time: AUTO_TIME_CREATE}];
  optional int64 deleted_at = 7;
}
```

The databases do not have the same features. `collation` has no effect on SQLite and PostgreSQL. `where` has no effect on MySQL and MariaDB, where a unique index with it is refused. A write that breaks a check is a `ConstraintError`.

## Generate the Client

```yaml
# buf.gen.yaml
plugins:
  - local: protoc-gen-go
    out: api
    opt: paths=source_relative
  - local: ["go", "tool", "protoc-gen-protent"]
    out: internal/pkg/database/db
    strategy: all
    opt:
      - import_path=example.com/app/internal/pkg/database/db
```

`strategy: all` is required, because one client holds the tables of every file. `import_path` is the import path of the `out` directory.

Two parameters are optional:

- `func.<name>=import/path;Ident` registers a Go function for `default_func` and `update_func`.
- `comments=true` writes the comments of the proto to the tables and columns of the database, where it has comments.

## Use the Client

```go
client := db.NewClient(drv)

created, err := client.Admin.Create().SetAdmin(msg).Save(ctx) // *dbpb.Admin

admins, err := client.Admin.Query().
	Where(admin.UsernameContainsFold("bob")).
	Order(admin.ById()).
	Limit(20).
	All(ctx) // []*dbpb.Admin
```

### Update with a Message

`SetAdmin(msg)` copies the fields of a message. On an update it also writes the zero fields, so a message with only some of its fields clears the others. Name the fields that the request may change:

```go
updated, err := client.Admin.UpdateOneID(id).
	SetAdmin(msg, protent.Only(admin.FieldUsername, admin.FieldRoles)).
	Save(ctx)
```

`protent.Except` and `protent.SkipZero` are the alternatives. A sensitive field that is empty is never copied, so a cleared message can be sent back. `id` is copied on creation only, and only if it is a string without `default_func`.

### Errors

| Test | Meaning |
|---|---|
| `protent.IsNotFound(err)` | There is no such row, or the added condition of an `UpdateOneID` does not hold |
| `protent.IsConstraintError(err)` | A unique index, a foreign key, or a check |

### Transactions

```go
err := client.WithTx(ctx, func(ctx context.Context, tx *db.Client) error {
	n, err := tx.Sku.Update().
		Where(sku.IdEQ(id), sku.StockGTE(quantity)).
		AddStock(-quantity).
		Save(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrOutOfStock
	}
	return tx.Order.Create().SetOrder(order).Exec(ctx)
}, protent.Retry(3))
```

`Retry` runs the function again after a deadlock, a lock timeout, or a serialization failure, so the function must not do anything outside of the database. `protent.InTx` returns a result, and `tx.OnCommit` runs a function once the changes are kept.

### Joins and Reports

`protent.QueryAs` reads the result of any query into a message, a table or not:

```go
rows, err := protent.QueryAs[apiv1.DaySales](ctx, client, sql.Expr(
	"SELECT day, SUM(amount) AS amount FROM payments WHERE day >= ? GROUP BY day", from))
```

The statement reaches the database as it is, so on PostgreSQL the placeholder is `$1`. The README shows how to write one that runs on every database.

## Relations

`references` names the message a column points to. It generates predicates and methods that load the other side. They return maps, because the messages have no fields for relations, and read many rows with one query:

```go
// The posts of authors whose email contains a text.
posts, err := client.Post.Query().
	Where(post.HasAuthorIdWith(author.EmailContains("example.com"))).
	All(ctx)

// The author of each post, by the ID of the author.
authorOf, err := client.Post.LoadAuthorId(ctx, posts...) // map[int64]*blogpb.Author

// The posts of each author, by the ID of the author.
postsOf, err := client.Author.LoadPostByAuthorId(ctx, authors, func(q *db.PostQuery) {
	q.Where(post.DeletedAtIsNil()).Order(post.ByCreatedAt(sql.OrderDesc()))
}) // map[int64][]*blogpb.Post
```

A row that does not exist has no entry in the map.

With `on_delete` the column is a foreign key as well: `ON_DELETE_CASCADE`, `ON_DELETE_RESTRICT`, or `ON_DELETE_SET_NULL`. The field must be `optional` or `required`, because an unset plain field is stored as zero, and the column must be `unique` or the first one of an index.

## Migrate

`client.Migrate(ctx)` creates the tables and adapts those that exist. It adds and changes columns, indexes, checks, and foreign keys. It drops no table and no column by default.

`client.WriteMigration(ctx, w)` writes the statements without running them. Read them before a release that changes a table with rows:

- A renamed field is a new column. Set `name` to the old name to keep the values.
- A new unique index, check, or foreign key fails if a row does not meet it. Correct those rows first.
- SQLite writes a table again when one of its columns changes. Make a backup first.

The `orm` template migrates when it starts, which suits one instance. With several, make it a step of its own before the servers start.

## Sensitive Columns

Queries return columns marked `sensitive` like the others. Clear them before a message leaves the service, with the generated `Redact`, or with `protent.RedactDeep` for messages around it. The `orm` template does this for every generated handler in `internal/pkg/respond`. Handlers written by hand, and logs, are not covered.

## Databases

MySQL 8, MariaDB, PostgreSQL and SQLite. The module contains no database driver.

- MySQL and MariaDB need `parseTime=true` in the DSN for `Timestamp` fields.
- SQLite needs foreign keys turned on for `Migrate`.
- PostgreSQL ends a transaction after any error, also after a `ConstraintError` that the function handles. Later statements and the commit fail. Rows created with an ID of their own do not move its sequence, so set it after an import.

Support for PostgreSQL is not in `v0.1.0-rc.1`. It comes with the next release.

SQL is built by a copy of Ent's `dialect` packages, imported from `github.com/go-sphere/protent/ent`. Its types are not those of `entgo.io/ent`.

## Learn More

- [`examples/shop`](https://github.com/go-sphere/protent/tree/master/examples/shop) is a project with 25 tables, an HTTP API, and jobs in the background. Its README says where to find each pattern, such as stock without overselling, idempotent requests, an outbox, and pages by key.
- The [README](https://github.com/go-sphere/protent#readme) describes the details of each database, and the differences from Ent.
- The `sphere-protent` [skill](https://github.com/go-sphere/skills) helps coding agents write tables and services.
