---
title: Authentication
weight: 45
---

Sphere has the building blocks for token authentication and role permissions. It has no user table and no login endpoint: those belong to your project. `sphere-layout` and `sphere-telegram-layout` ship a complete password login for the dashboard, and this page explains the parts they are made of.

| Package | Role |
| --- | --- |
| `sphere/server/auth/jwtauth` | Signs and verifies HMAC JWTs |
| `sphere/server/middleware/auth` | Reads the token of a request, verifies it, and checks roles |
| `sphere/server/auth/authorizer` | Reads the authenticated caller from a `context.Context` |
| `sphere/server/auth/oauth` | Signs users in with GitHub or an OpenID Connect provider |
| `sphere/server/auth/acl` | In-memory table of which role may use which resource |
| `sphere/server/middleware/ratelimiter` | Limits login attempts |
| `sphere/utils/secure` | Hashes and checks passwords |

## Protect routes

Build one `JwtAuth` per secret, and put the middleware on the group that needs a login:

```go
tokens := jwtauth.NewJwtAuth[jwtauth.RBACClaims[int64]](conf.JWTSecret)

authMiddleware := auth.NewAuthMiddleware(tokens,
    auth.WithPrefixTransform(auth.AuthorizationPrefixBearer))

public := engine.Group("/")
private := engine.Group("/", authMiddleware)
```

Pass `public` or `private` to the generated `Register*HTTPServer` functions. A request without a valid token gets a 401 before it reaches your service. The type parameter of `RBACClaims` is the type of your user ID, an integer or a string.

The middleware returns an error, which the engine's error handler renders. Install `stdx.WithErrorHandler(httpz.AbortWithJsonError)`, as the templates do, to get the usual JSON envelope.

To let anonymous requests through and only recognise a caller who has a token, add `auth.WithAbortOnError(false)`. A caller whose token cannot be checked because of a server failure is a guest too; the access log then has the reason as `auth_error`.

## Read the caller

Services only see a `context.Context`. Use `authorizer.ContextUtils` with the same ID type:

```go
func (s *Service) GetProfile(ctx context.Context, _ *apiv1.GetProfileRequest) (*apiv1.GetProfileResponse, error) {
    uid, err := authorizer.ContextUtils[int64]{}.GetCurrentID(ctx)
    if err != nil {
        return nil, err // 401
    }
    return s.profile(ctx, uid)
}
```

`GetCurrentRoles` and `GetCurrentSubject` read the rest of the claims. `CheckAuthID(ctx, ownerID)` fails when the caller is somebody else. With another ID type, such as `int` instead of `int64`, every lookup reports that the caller is not logged in.

## Role permissions

Fill the ACL at startup, then add the permission middleware inside the authenticated group:

```go
permissions := acl.NewACL()
permissions.Allow("admin", "orders:write")
permissions.Allow("admin", "orders:read")
permissions.Allow("viewer", "orders:read")

orders := private.Group("/", auth.NewPermissionMiddleware[int64]("orders:write", permissions))
```

A caller with none of the allowed roles gets a 403. Names are compared exactly, there are no wildcards, and anything not allowed is denied. The roles come from the claims. With `JwtAuth` as the parser those are the roles at login, so a role you take away still works until the token expires; [Refresh and log out](#refresh-and-log-out) shows how to end it at once.

The ACL must not change while requests are served. For permissions that change at run time, implement `auth.AccessControl` yourself; it has one method, `IsAllowed(role, resource string) bool`.

## Log in

Store `secure.CryptPassword(password)` when the account is created. On login, check the password and issue a token:

```go
func (s *Service) issueToken(ctx context.Context, user *User, password string) (string, error) {
    if !secure.IsPasswordMatch(password, user.PasswordHash) {
        return "", errInvalidCredentials
    }
    claims := jwtauth.NewRBACClaims(user.ID, user.Name, user.Roles, time.Now().Add(time.Hour))
    return s.tokens.GenerateToken(ctx, claims)
}
```

- Answer an unknown user and a wrong password with the same error, so that the endpoint does not tell which accounts exist.
- `ParseToken` rejects a token without an expiry. `NewRBACClaims` sets one.
- `NewJwtAuth` panics on an empty secret. Load it from your configuration: a secret generated at startup logs everybody out on each restart, and differs between replicas.

### Limit login attempts

Apply the rate limiter to the login operation only. The generated `Endpoints*` table and `Operation*` constants name it, so the limit follows the route when its path changes:

```go
authRoute := engine.Group("/")
authRoute.Use(selector.NewSelectorMiddleware(
    selector.MatchFunc(httpz.MatchOperation(
        authRoute.BasePath(),
        dashv1.EndpointsAuthService[:],
        dashv1.OperationAuthServiceLoginWithPassword,
        dashv1.OperationAuthServiceRefreshToken,
    )),
    // One attempt per second for each client IP, with bursts of 5.
    ratelimiter.NewRateLimiterByClientIP(time.Second, 5, time.Hour),
)...)
dashv1.RegisterAuthServiceHTTPServer(authRoute, service)
```

Behind a reverse proxy, set the [trusted proxies](/docs/guides/http-runtime#limits-timeouts-and-trusted-proxies) first. Without them every client has the proxy's address and shares one limit. The counters live in the process: with three replicas, a client gets three times the limit.

## Browser sessions

Page loads, `<img>` and `EventSource` cannot send an `Authorization` header. Let the middleware fall back to a cookie:

```go
authMiddleware := auth.NewAuthMiddleware(tokens,
    auth.WithLoader(func(ctx httpx.Context) (string, error) {
        if header := ctx.Header(auth.AuthorizationHeader); header != "" {
            return header, nil
        }
        if ctx.Method() != http.MethodGet {
            return "", nil // no token: 401
        }
        if token, err := ctx.Cookie("auth_token"); err == nil {
            return token, nil
        }
        return "", nil
    }),
    auth.WithPrefixTransform(auth.AuthorizationPrefixBearer))
```

Set the cookie at login with `HttpOnly`, `SameSite=Lax`, and `Secure` behind TLS. `Lax` keeps other sites from sending it with a `POST`, but another subdomain counts as the same site, which is why the loader reads it for `GET` only. A link from any site sends it too, so a `GET` must not change anything.

### Refresh and log out

A JWT alone is valid until it expires. The dashboard in the templates uses two tokens and a session row in the database, whose key is the ID of the access token:

| Token | Lifetime | Holds |
| --- | --- | --- |
| Access | 1 hour | User ID, roles, and the key of the session |
| Refresh | 24 hours | ID and key of the session |

- Both end with the row. The auth middleware gets `Service.Authenticate` as its parser instead of `JwtAuth`: it checks the row and replaces the roles in the claims by the current ones, for two queries on each request. Without it, a deleted admin could go on for up to an hour, and create another account meanwhile.
- Sign them with different secrets, or a refresh token passes as an access token whose user ID is the session ID.
- Each refresh revokes the old session and creates a new one. Do it with a conditional update, so that only one of two concurrent refreshes succeeds.
- Log out on the server. Scripts cannot delete an `HttpOnly` cookie, so a client that only forgets its token stays logged in. The endpoint deletes the cookie and revokes the session.

`internal/service/dash/auth.go` and `internal/server/dash` in `sphere-layout` have the full implementation.

## API keys and other tokens

The middleware accepts any `authorizer.Parser`. A parser turns a token into claims, which are any type with `GetUID`, `GetSubject` and `GetRoles`:

```go
parser := authorizer.ParserFunc[int64, jwtauth.RBACClaims[int64]](
    func(ctx context.Context, key string) (jwtauth.RBACClaims[int64], error) {
        account, err := store.FindByKey(ctx, key)
        if errors.Is(err, ErrNoAccount) {
            return jwtauth.RBACClaims[int64]{}, httpx.NewUnauthorizedError("invalid API key")
        }
        if err != nil {
            // The database is down. Without a status this would be a 401 too.
            return jwtauth.RBACClaims[int64]{}, httpx.WithStatus(http.StatusServiceUnavailable, err)
        }
        return jwtauth.NewRBACClaims(account.ID, account.Name, account.Roles, time.Time{}), nil
    })

engine.Group("/webhooks", auth.NewAuthMiddleware(parser, auth.WithHeaderLoader("X-API-Key")))
```

To sign users in with GitHub or an OpenID Connect provider, see [Sign in with GitHub or OIDC](/docs/guides/oauth-sign-in). It ends with your own token as above.

## Related

- [HTTP Runtime](/docs/guides/http-runtime): middleware order, trusted proxies, and tests
- [Error Handling](/docs/guides/error-handling)
- [Customizing the Stack](/docs/guides/customizing-stack)
