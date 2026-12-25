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

To let anonymous requests through and only recognise a caller who has a token, add `auth.WithAbortOnError(false)`.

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

A caller with none of the allowed roles gets a 403. Names are compared exactly, there are no wildcards, and anything not allowed is denied. The roles come from the token, so a role you take away still works until that token expires.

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
        if token, err := ctx.Cookie("auth_token"); err == nil {
            return token, nil
        }
        return "", nil // no token: 401
    }),
    auth.WithPrefixTransform(auth.AuthorizationPrefixBearer))
```

When only the cookie matters, `auth.WithCookieLoader("auth_token")` is enough. Set the cookie at login with `HttpOnly`, `SameSite=Lax`, and `Secure` behind TLS. `Lax` keeps other sites from sending it with a `POST`, but not with a link, so a `GET` must not change anything.

### Refresh and log out

A JWT is valid until it expires, and the server cannot take it back. The dashboard in the templates therefore uses two tokens:

| Token | Lifetime | Holds | Can be revoked |
| --- | --- | --- | --- |
| Access | 1 hour | User ID and roles | No |
| Refresh | 24 hours | ID and key of a session row in the database | Yes, through the row |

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

For OAuth or another identity provider, exchange the provider's token once at login, find or create the local user, and then issue your own token as above.

## Related

- [HTTP Runtime](/docs/guides/http-runtime): middleware order, trusted proxies, and tests
- [Error Handling](/docs/guides/error-handling)
- [Customizing the Stack](/docs/guides/customizing-stack)
