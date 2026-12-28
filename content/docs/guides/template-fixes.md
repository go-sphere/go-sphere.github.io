---
title: Fixes to Port by Hand
weight: 46
---

A project owns its copy of the template, so bumping `sphere` does not bring in what was fixed in the template itself. This page lists the fixes of December 2026 that can lose data or leave a login open. Each has a check and the smallest change, for projects that cannot merge the whole template.

They concern projects made from `sphere-layout` and `sphere-telegram-layout`; the first and the last also `sphere-orm-layout`. If your project has a `.sphere/layout.lock.json` and is close to the template, update it with the skill `sphere-sync` instead.

| Fix | Without it | Affected if |
| --- | --- | --- |
| [SQLite keeps removed columns](#sqlite-keeps-removed-columns) | Renaming or removing a field deletes its data at the next start, without an error. | The database is SQLite. |
| [Access tokens end with the session](#access-tokens-end-with-the-session) | A deleted or demoted admin goes on until the token expires. | The dashboard uses the bare `JwtAuth`. |
| [The cookie counts for GET only](#the-cookie-counts-for-get-only) | A page on another subdomain can act as the admin. | The dashboard accepts the `auth_token` cookie. |
| [Secrets from the environment](#secrets-from-the-environment) | `${NAME}` in `config.json` is used as the literal text. | You want secrets out of the file. |

The commands for the dashboard need `$TOKEN` and `$REFRESH` of a running test instance:

```bash
LOGIN=$(curl -s localhost:8800/api/auth/login -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"..."}')
TOKEN=$(echo "$LOGIN" | jq -r .data.access_token)
REFRESH=$(echo "$LOGIN" | jq -r .data.refresh_token)
```

## SQLite Keeps Removed Columns

SQLite cannot change most things about a column in place, so the migration writes a new table from the Ent schema and drops the old one. A column that is no longer in the schema is gone with its values, although `auto_migrate_drop` is off. Any other change of the same table can trigger it.

**Check.** No output means that the fix is missing:

```bash
grep -rn keepRemoved internal/pkg/database/client
```

**Until it is fixed**, copy the database file before you start a version with a changed schema.

**Change.** Copy the function `keepRemoved` from [`internal/pkg/database/client/client.go`](https://github.com/go-sphere/sphere-layout/blob/master/internal/pkg/database/client/client.go), and use it where the migration options are built:

```go
	} else if config.Type == dialect.SQLite {
		migrateOpts = append(migrateOpts, schema.WithDiffHook(keepRemoved))
	}
```

`schema` is `entgo.io/ent/dialect/sql/schema`. A project without `auto_migrate_drop` always adds the hook for SQLite. The function imports `ariga.io/atlas/sql/schema`, so run `go mod tidy` to make it a direct dependency.

A kept `NOT NULL` column without a default becomes nullable, so that new rows can leave it out. Data that is already lost does not come back; look for it in a backup.

**`sphere-orm-layout`** has the fix in `protent` from v0.1.0-rc.3:

```bash
go get github.com/go-sphere/protent@v0.1.0-rc.3
make gen/all
```

## Access Tokens End With the Session

The access token is a JWT that the middleware only checked by its signature. Revoking the session, changing the password, or deleting the admin stopped the next refresh, not the token.

**Check.** Log out, then use the old token. Fixed: 401. Affected: 200 and the list.

```bash
curl -s -o /dev/null localhost:8800/api/auth/logout -H 'Content-Type: application/json' \
  -d "{\"refresh_token\":\"$REFRESH\"}"
curl -s -w ' %{http_code}\n' localhost:8800/api/admin/list -H "Authorization: Bearer $TOKEN"
```

**Change.** In this order:

1. The access token must name its session. Where it is created (`createAdminToken` in `internal/service/dash/auth.go`), its `ID` has to be the `SessionKey` of the session row:

   ```go
   authClaims.ID = newUUID.String() // also passed to SetSessionKey
   ```

   If this line is missing, add it before the next step, or nobody can use the dashboard.
2. Copy the method `Authenticate` from [`internal/service/dash/auth.go`](https://github.com/go-sphere/sphere-layout/blob/master/internal/service/dash/auth.go). It looks up the session and reads the current roles of the admin.
3. Make it the parser of the middleware in `internal/server/dash/web.go`, in place of `jwtAuthorizer`:

   ```go
   authMiddleware := auth.NewAuthMiddleware(
   	authorizer.ParserFunc[int64, jwtauth.RBACClaims[int64]](w.service.Authenticate),
   ```

If step 1 was needed, tokens issued before the deployment have no session and get 401. A client that refreshes on 401 recovers by itself; for the others, users log in again. A password change ends the old token of the same device too, so the frontend has to take the new tokens from the response. Every request now costs two lookups by index or primary key. A stream that is already open is not checked again.

## The Cookie Counts for GET Only

The dashboard also accepts its token from the `auth_token` cookie, for page loads, `<img>` and `EventSource`. `SameSite=Lax` does not stop a page on another subdomain of the same site from sending it with a POST.

**Check.** Send a write with the cookie only. The empty body creates nothing. Fixed: 401. Affected: 400 or another answer of the service.

```bash
curl -s -w ' %{http_code}\n' -X POST localhost:8800/api/admin/create \
  --cookie "auth_token=$TOKEN" -H 'Content-Type: application/json' -d '{}'
```

**Change.** In the loader of the auth middleware in `internal/server/dash/web.go`, before it reads the cookie:

```go
			if ctx.Method() != http.MethodGet {
				return "", nil
			}
```

Then make sure that no GET route changes anything, and that your frontend sends the `Authorization` header with its writes.

## Secrets From the Environment

**Check.** `NewConfig` in `internal/config/config.go` has no `provider.NewExpandEnv`. Do not confuse it with `file.WithExpandEnv()`, which expands variables in the *path* of the file, not in its content.

**Change.** With `confstore` v0.1.0:

```go
	config, err := confstore.Load[Config](provider.NewExpandEnv(file.New(path)), codec.JsonCodec())
```

A string can then be `"${DASH_JWT}"`. A variable that is not set is an error at startup, and so is a `${...}` that was meant literally: search the existing files for it first.

```bash
grep -n '${' config.json
```
