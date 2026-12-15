# Auth and Sessions

Three credential shapes converge on one session row: email+password, Google ID token, GitHub access token. A session is a Postgres row addressed by its UUID (`X-Session-Id`) — there is no signed token, no refresh flow, and no token-signing key in the code. The API key (`x-api-key`) authenticates the caller; the session authenticates the user.

## The three sign-ins

| Path | Proof | Handler accepts | Service result |
|------|-------|-----------------|----------------|
| `Register` | `email`, `password`, `first_name`, `last_name` | — | user + `credential` identity + first session, one transaction |
| `Login` | `email`, `password` | — | a new session row |
| `OAuthSignIn` | `provider` + proof (oneof) | Google → `id_token`, GitHub → `access_token` | existing identity's user, linked by verified email, or a brand-new user — always a new session |

Register rules (`services/auth`): email is trimmed/lowercased; empty email, empty password, or password > 1024 bytes → `invalid_argument`. Login maps the same failures to `unauthenticated` — one answer (`ErrInvalidCredentials`) for unknown email, empty credential hash, and wrong password alike. Passwords hash with Argon2id (memory 19 MiB, 2 iterations, parallelism 1, 16-byte salt, 32-byte key); `Verify` rejects stored hashes whose parameters fall outside fixed bounds before comparing.

Every issued session snapshots the client-info context (IP, user-agent, parsed browser/OS/device) and, when geo tracking is on and the IP is public, country/city from IPGeolocation — a geo failure is logged and the session is still issued with blank location.

```mermaid
sequenceDiagram
    autonumber
    participant C as caller
    participant H as AuthHandler
    participant S as AuthService / OAuthService
    participant V as verifier (Google/GitHub)
    participant R as cached users/sessions
    participant M as Postgres

    C->>H: Register / Login / OAuthSignIn<br/>+ x-api-key + client headers
    H->>S: input + ClientInfoFrom(ctx)
    alt OAuth
        S->>V: verify proof
        V-->>S: OAuthProfile (verified email required)
    end
    S->>S: hash or verify password (Argon2id)
    S->>R: register tx / create session<br/>(user + identity + session rows)
    R->>M: SQL functions (register_user / register_oauth_user / sessions_create)
    M-->>S: committed
    S-->>H: AuthSession { session_id, user }
    H-->>C: session_id is the credential from here on
    note over S,M: OAuth sign-in branch - identity found: user, email found: link identity, neither: register_oauth_user
```

## Session lifecycle

- **Issue**: `expires_at = now + SESSION_TTL` (default 168h). `sessions_create` first deletes that user's expired rows and rows revoked more than 7 days ago.
- **Validate**: the session interceptor resolves `X-Session-Id` through the cached session lookup; revoked (`revoked_at` set) or expired (`expires_at ≤ now`) → `unauthenticated`. Full cache read path: [Cache](cache.md).
- **Slide**: on authenticated unary calls, the activity interceptor touches the session at most once per 6h (Redis throttle key): `last_seen_at = now`, `expires_at = min(now + SESSION_TTL, created_at + SESSION_MAX_LIFETIME)` — the absolute cap (default 336h) always wins. Streaming calls do not touch.
- **End one**: `Logout` revokes the caller's own session header value; `RevokeSession` revokes a named session of the caller. Revoke is scoped by `user_id` in SQL — a foreign or unknown id updates zero rows and still answers 200 (but see the negative-cache quirk in [Cache](cache.md)).
- **End all**: `LogoutAll` revokes every live session and writes a fresh session epoch (24h) that instantly invalidates cached session entries for the user.
- **Expire**: `UserService.Cleanup` (api-key only, batch 1–10000) deletes rows where `expires_at ≤ now()` or revoked more than 7 days ago.

```mermaid
graph TB
    START(["start: an authenticated RPC"]) --> KEY{"x-api-key valid?"}
    KEY -->|"no"| EK(["end: unauthenticated"])
    KEY -->|"yes"| PROC{"session procedure?"}
    PROC -->|"no (8 api-key-only)"| HAND["handler runs"] --> EH(["end: 200 or typed code"])
    PROC -->|"yes"| HDR{"X-Session-Id parses as UUID?"}
    HDR -->|"missing / malformed"| EK
    HDR -->|"yes"| LOOKUP{"cached lookup:<br/>live, unrevoked, unexpired,<br/>epoch current?"}
    LOOKUP -->|"no"| EK
    LOOKUP -->|"yes"| TOUCH["activity touch if 6h throttle<br/>key absent (unary only)"] --> HAND
```

## OAuth details

Provider enum on the wire: `OAUTH_PROVIDER_GOOGLE`, `OAUTH_PROVIDER_GITHUB` (`UNSPECIFIED` and mismatched proof fields → `invalid_argument` at the handler). The service re-checks: non-OAuth provider or blank proof → `invalid_argument`; verifier failure → `unauthenticated` with `oauth-error: verification_failed`; missing subject/email → `invalid_argument`; unverified email → `failed_precondition` with `oauth-error: email_unverified`.

| Verifier | Checks |
|----------|--------|
| Google (`id_token`) | RS256 against Google's JWKS (`https://www.googleapis.com/oauth2/v3/certs`, 1h refresh, 5s fetch timeout); issuer `accounts.google.com`; audience contains `GOOGLE_CLIENT_ID`; `sub` and `email` present; profile carries `email_verified` through to the service gate |
| GitHub (`access_token`) | `GET api.github.com/user` + `/user/emails` with the bearer token (1 MiB body cap); requires a primary **and** verified email — that email then counts as verified; account id is the numeric user id as string |

Sign-in resolution, in order: identity `(provider, provider_account_id)` exists → that user gets a session. Else a user with the verified email exists → create the identity for them (conflict → `already_exists`/`provider_linked`), mark their email verified if unset, then a session. Else → register user + identity + session in one transaction (`register_oauth_user`); a lost race falls back to the now-existing identity's session.

`LinkOAuthAccount` (session required) re-verifies the proof, then demands the profile email equals the caller's account email (`failed_precondition`/`email_mismatch` otherwise). An identity already bound to another user, or a second identity for the same provider on this user, answers `already_exists`/`provider_linked`. Linking marks the account email verified if unset. `ListLinkedAccounts` returns OAuth identities only — the `credential` identity is filtered out.

## Profile and account reads

`GetMe` reads the session's user (cache-aside). `UpdateProfile` requires both names non-blank after trim, each ≤ 50 runes (`invalid_argument` otherwise — there is no single-field update); the display name is rebuilt as `first + " " + last`. `ListSessions` returns live sessions current-first (`current` flags the header session). `GetUsage` is the usage snapshot — [Payments and Usage](payments-and-usage.md).

## See also

- [Request Flow](request-flow.md) · [Cache](cache.md) · [RPC API](../reference/rpc-api.md)
