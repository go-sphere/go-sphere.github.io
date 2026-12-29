---
title: Sign in with GitHub or OIDC
weight: 46
---

The package [`sphere/server/auth/oauth`](https://pkg.go.dev/github.com/go-sphere/sphere/server/auth/oauth) lets users sign in with GitHub or any OpenID Connect provider, such as Google or Keycloak. It tells you who the user is. The account table, the decision who may enter, and the session are yours: at the end you issue the same token as after a password login.

It needs `sphere` v0.1.0 or later.

## How it works

1. The page asks your API to begin. It gets a URL of the provider and a secret, keeps the secret in `sessionStorage`, and goes to the URL.
2. The user agrees, and the provider redirects to your callback with a code.
3. The page posts the code together with the secret. Your API asks the provider who the user is, and answers with your own token.

The server stores nothing between the steps, so any replica can answer each of them. `state`, the PKCE verifier and the nonce are derived from the secret. A callback link opened in another browser fails there, because that browser does not have the secret.

The examples below extend the dashboard of `sphere-layout`.

## Configure

Create an OAuth app at the provider. The redirect URL to register is yours followed by the name of the provider: `https://app.example.com/oauth/callback/github`. GitHub compares it exactly, and answers "The redirect_uri is not associated with this application" when it differs. Build the client at startup and give it to your service:

```go
client, err := oauth.New("https://app.example.com/oauth/callback",
    oauth.NewGitHub(conf.GitHub.ClientID, conf.GitHub.ClientSecret))
```

For OpenID Connect, pick a name and pass the issuer. `NewOIDC` reads the configuration of the issuer over the network, and fails if it cannot:

```go
google, err := oauth.NewOIDC(ctx, "google", "https://accounts.google.com",
    conf.Google.ClientID, conf.Google.ClientSecret)
```

The name becomes part of the redirect URL and of the stored accounts, so do not change it later.

## Store the accounts

Link the provider's account to yours in a table of its own:

```go
// OAuthAccount links an account at a provider to an admin.
type OAuthAccount struct {
    ent.Schema
}

func (OAuthAccount) Fields() []ent.Field {
    times := DefaultTimeProtoFields([2]int{6, 7})
    return []ent.Field{
        field.Int64("id").Annotations(entproto.Field(1)).Unique().Immutable().DefaultFunc(idgenerator.NextId),
        field.Int64("uid").Annotations(entproto.Field(2)).Immutable().Comment("The admin it signs in"),
        field.String("provider").Annotations(entproto.Field(3)).Immutable().MaxLen(32),
        field.String("subject").Annotations(entproto.Field(4)).Immutable().MaxLen(255).Comment("The ID of the account at the provider"),
        field.String("username").Annotations(entproto.Field(5)).Default("").Comment("For display"),
        times[0], times[1],
    }
}

func (OAuthAccount) Indexes() []ent.Index {
    return []ent.Index{index.Fields("provider", "subject").Unique()}
}

func (OAuthAccount) Annotations() []schema.Annotation {
    return []schema.Annotation{entproto.Message()}
}
```

> [!WARNING]
> Find accounts by `provider` and `subject` only, also in an allowlist. A username or an email address can be given up and registered by somebody else, who would then get into the old account.

## Add the endpoints

Beginning and completing are public and belong to `AuthService` in `proto/dash/v1/auth.proto`:

```protobuf
rpc BeginOAuthLogin(BeginOAuthLoginRequest) returns (BeginOAuthLoginResponse) {
  option (google.api.http) = {
    post: "/api/auth/oauth/begin"
    body: "*"
  };
}
rpc CompleteOAuthLogin(CompleteOAuthLoginRequest) returns (CompleteOAuthLoginResponse) {
  option (google.api.http) = {
    post: "/api/auth/oauth/complete"
    body: "*"
  };
}
```

```protobuf
message BeginOAuthLoginRequest {
  string provider = 1 [(buf.validate.field).required = true];
}

message BeginOAuthLoginResponse {
  string authorize_url = 1;
  // Keep it in this browser and send it back in OAuthCallback.
  string secret = 2;
}

// OAuthCallback is what the browser brings back from the provider.
message OAuthCallback {
  // From the path of the callback.
  string provider = 1 [(buf.validate.field).required = true];
  // From BeginOAuthLoginResponse.
  string secret = 2;
  // The query parameters of the callback.
  string code = 3;
  string state = 4;
  string error = 5;
}

message CompleteOAuthLoginRequest {
  OAuthCallback callback = 1 [(buf.validate.field).required = true];
}

// CompleteOAuthLoginResponse has the same fields as LoginWithPasswordResponse.
message CompleteOAuthLoginResponse {
  string access_token = 1;
  string refresh_token = 2;
  int64 expires_at = 3;
  repeated string permissions = 4;
}
```

Run `make gen/all` and implement them:

```go
func (s *Service) BeginOAuthLogin(_ context.Context, request *dashv1.BeginOAuthLoginRequest) (*dashv1.BeginOAuthLoginResponse, error) {
    attempt, err := s.oauth.Begin(request.Provider)
    if err != nil {
        return nil, httpx.NotFoundError(err, "unknown sign-in provider")
    }
    return &dashv1.BeginOAuthLoginResponse{AuthorizeUrl: attempt.URL, Secret: attempt.Secret}, nil
}

func (s *Service) CompleteOAuthLogin(ctx context.Context, request *dashv1.CompleteOAuthLoginRequest) (*dashv1.CompleteOAuthLoginResponse, error) {
    who, err := s.identify(ctx, request.Callback)
    if err != nil {
        return nil, err
    }
    token, err := dao.WithTx(ctx, s.db.Client, func(ctx context.Context, client *ent.Client) (*AdminToken, error) {
        account, err := client.OAuthAccount.Query().
            Where(oauthaccount.ProviderEQ(who.Provider), oauthaccount.SubjectEQ(who.Subject)).
            Only(ctx)
        if ent.IsNotFound(err) {
            return nil, httpx.NewForbiddenError("this account is not linked to an admin")
        }
        if err != nil {
            return nil, err
        }
        administrator, err := client.Admin.Get(ctx, account.UID)
        if ent.IsNotFound(err) {
            return nil, httpx.NewForbiddenError("this account is not linked to an admin")
        }
        if err != nil {
            return nil, err
        }
        return s.createAdminToken(ctx, client, administrator)
    })
    if err != nil {
        return nil, err
    }
    setAuthCookie(ctx, token.AccessToken, int(AuthTokenValidDuration.Seconds()))
    return &dashv1.CompleteOAuthLoginResponse{
        AccessToken:  token.AccessToken,
        RefreshToken: token.RefreshToken,
        ExpiresAt:    token.ExpiresAt,
        Permissions:  s.permissionsOf(token.Admin.Roles),
    }, nil
}

// identify asks the provider who the user is. Do not call it in a transaction:
// it waits for another server.
func (s *Service) identify(ctx context.Context, callback *dashv1.OAuthCallback) (oauth.Identity, error) {
    who, err := s.oauth.Complete(ctx, callback.Provider, callback.Secret, oauth.Callback{
        Code: callback.Code, State: callback.State, Error: callback.Error,
    })
    switch {
    case err == nil:
        return who, nil
    case errors.Is(err, oauth.ErrDenied):
        return who, httpx.BadRequestError(err, "the sign-in was cancelled")
    case errors.Is(err, oauth.ErrInvalidState), errors.Is(err, oauth.ErrRejected), errors.Is(err, oauth.ErrUnknownProvider):
        return who, httpx.BadRequestError(err, "the sign-in has expired, please start again")
    default: // the provider is down, or the client secret is wrong
        return who, httpx.WithStatus(http.StatusBadGateway, err, "the sign-in provider does not answer, please try later")
    }
}
```

An account that is not linked gets a 403 here. Return a new error for it, as above: the error parser of the template looks for Ent errors first, so a wrapped one would become a 404. If anybody may register, create the user at that point instead. Do not link to an existing user because the email address is the same, unless `EmailVerified` is true and you trust that provider with every account.

Add both operations to the rate limiter in `internal/server/dash/web.go`, next to `OperationAuthServiceLoginWithPassword`.

## Receive the callback

`sphere-admin` keeps its routes after the `#` of the URL, where a provider cannot redirect to. A small route passes the callback on:

```go
w.engine.Group("/").GET("/oauth/callback/:provider", func(ctx httpx.Context) error {
    ctx.SetHeader("Cache-Control", "no-store")
    return ctx.Redirect(http.StatusFound,
        "/dash/#/oauth/"+url.PathEscape(ctx.Param("provider"))+"?"+ctx.RawQuery())
})
```

A frontend with ordinary paths does not need it: use the URL of its page as the redirect URL.

## The page

```ts
const KEY = "oauth-secret";

// On the login page.
export async function beginLogin(provider: string) {
  const { authorize_url, secret } = await api.beginOAuthLogin({ provider });
  sessionStorage.setItem(KEY, secret);
  location.assign(authorize_url);
}

// On the page /oauth/:provider.
export async function completeLogin(provider: string, query: URLSearchParams) {
  const secret = sessionStorage.getItem(KEY) ?? "";
  sessionStorage.removeItem(KEY);
  return api.completeOAuthLogin({
    callback: {
      provider,
      secret,
      code: query.get("code") ?? "",
      state: query.get("state") ?? "",
      error: query.get("error") ?? "",
    },
  });
}
```

- `api` stands for the client generated from your Swagger document.
- In `sphere-admin`, add the page to `publicPages`, since it opens before there is a login.
- Call `completeLogin` once: a code works one time. React's `StrictMode` runs effects twice in development.
- When it succeeds, replace the history entry, so that the code does not stay in the URL.

## Link an account

To let a logged-in admin link their account, add an operation to `AccountService`, which needs a login, that takes an `OAuthCallback` too. Call `identify`, and store the result with the user ID of the caller:

```go
func (s *Service) LinkOAuthAccount(ctx context.Context, request *dashv1.LinkOAuthAccountRequest) (*dashv1.LinkOAuthAccountResponse, error) {
    uid, err := s.GetCurrentID(ctx)
    if err != nil {
        return nil, err
    }
    who, err := s.identify(ctx, request.Callback)
    if err != nil {
        return nil, err
    }
    err = s.db.OAuthAccount.Create().
        SetUID(uid).
        SetProvider(who.Provider).
        SetSubject(who.Subject).
        SetUsername(who.Username).
        Exec(ctx)
    if ent.IsConstraintError(err) {
        return nil, httpx.NewWithStatus(http.StatusConflict, "this account is already linked")
    }
    if err != nil {
        return nil, err
    }
    return &dashv1.LinkOAuthAccountResponse{}, nil
}
```

It begins like a login. The page remembers in `sessionStorage` which of the two operations to call at the end.

## Without a frontend

An application that renders its pages on the server keeps the secret in a cookie instead, and completes in the callback route:

```go
const secretCookie = "__Host-oauth"

func setSecret(ctx httpx.Context, value string, maxAge int) {
    ctx.SetCookie(&http.Cookie{
        Name: secretCookie, Value: value, Path: "/", MaxAge: maxAge,
        HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
    })
}

func registerOAuth(route httpx.Router, client *oauth.Client, login func(httpx.Context, oauth.Identity) error) {
    route.GET("/oauth/begin/:provider", func(ctx httpx.Context) error {
        attempt, err := client.Begin(ctx.Param("provider"))
        if err != nil {
            return httpx.NotFoundError(err)
        }
        setSecret(ctx, attempt.Secret, 600)
        return ctx.Redirect(http.StatusFound, attempt.URL)
    })
    route.GET("/oauth/callback/:provider", func(ctx httpx.Context) error {
        secret, _ := ctx.Cookie(secretCookie) // without it, Complete fails
        setSecret(ctx, "", -1)
        who, err := client.Complete(ctx.Context(), ctx.Param("provider"), secret, oauth.Callback{
            Code: ctx.Query("code"), State: ctx.Query("state"), Error: ctx.Query("error"),
        })
        if err != nil {
            return err // map it as identify does above
        }
        return login(ctx, who) // set your session cookie and redirect
    })
}
```

`SameSite` has to be `Lax`: with `Strict` the browser does not send the cookie on the way back from the provider. The prefix `__Host-` stops other subdomains from planting a cookie of theirs.

## Other providers

For one that is neither GitHub nor OpenID Connect, implement [`oauth.Provider`](https://pkg.go.dev/github.com/go-sphere/sphere/server/auth/oauth#Provider): its name, the URL to send the user to, and the exchange of the code for an identity. The package example has a complete one.

In tests, give `NewGitHub` or `NewOIDC` an `http.Client` with a `Transport` of your own through `oauth.WithHTTPClient`. The same option is the place for a proxy or for retries.

## Related

- [Authentication](/docs/guides/authentication): tokens, sessions and permissions
- [HTTP Runtime](/docs/guides/http-runtime): rate limits behind a proxy
