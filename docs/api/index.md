# API Reference

All endpoints accept and return raw text or JSON. No authentication required for public pastes.

## Create Paste

```http
POST /api/paste
```

### Headers

| Header | Required | Description |
|--------|----------|-------------|
| `X-Slug` | No | Custom slug (random if not provided) |
| `X-Private` | No | Set to `true` for private paste |
| `X-Lang` | No | Language for syntax highlighting |
| `X-Burner` | No | Burner paste: deleted after N views |
| `X-TTL` | No | Auto-delete after a duration (e.g. `30m`, `24h`, `7d`) |

### Body

Raw text content of the paste.

### Response: 201 Created

```json
{
  "url": "https://paste.semi.sh/abc123"
}
```

For private pastes:

```json
{
  "url": "https://paste.semi.sh/private/abc123"
}
```

### Response: 409 Conflict

```json
{
  "error": "slug_exists"
}
```

### Response: 403 Forbidden

```json
{
  "error": "private_auth_not_configured"
}
```

Returned when `X-Private: true` is sent but the server has no `NASTE_PRIVATE_USER`/`NASTE_PRIVATE_PASS` configured.

### Examples

```bash
# Create paste
curl -X POST https://paste.semi.sh/api/paste -d "hello world"

# With custom slug
curl -X POST https://paste.semi.sh/api/paste \
  -H "X-Slug: mycode" \
  -d "content here"

# Private paste
curl -X POST https://paste.semi.sh/api/paste \
  -H "X-Private: true" \
  -H "X-Lang: go" \
  -d "package main"

# From file
curl -X POST https://paste.semi.sh/api/paste \
  -H "X-Slug: deploy" \
  -H "X-Lang: bash" \
  --data-binary @deploy.sh

# Burner paste (deleted after 3 views)
curl -X POST https://paste.semi.sh/api/paste \
  -H "X-Burner: 3" \
  -d "one-time secret"

# Auto-delete after 24 hours
curl -X POST https://paste.semi.sh/api/paste \
  -H "X-TTL: 24h" \
  -d "temporary note"
```

### No Binary? Use curl

The CLI is a thin wrapper over this API. A shell function gives you naste-like behavior with nothing to install:

```bash
# add to ~/.zshrc or ~/.bashrc
naste() { curl -s --data-binary @- https://paste.semi.sh/api/paste | sed 's/.*"url":"\([^"]*\)".*/\1/'; }

echo "hello world" | naste
# → https://paste.semi.sh/abc123
```

## Overwrite Paste

```http
PUT /api/paste/{slug}
```

Replaces the content of an existing paste. For private pastes, requires Basic Auth.

### Response: 200 OK

```json
{
  "status": "updated"
}
```

### Response: 401 Unauthorized

```
WWW-Authenticate: Basic realm="Private Paste"
```

### Examples

```bash
# Overwrite public paste
curl -X PUT https://paste.semi.sh/api/paste/mycode -d "updated content"

# Overwrite private paste (requires auth)
curl -X PUT -u admin:secret https://paste.semi.sh/api/paste/secrets -d "new secrets"
```

## List Pastes

```http
GET /api/pastes
```

Returns metadata for all public and private pastes. Requires admin auth (`NASTE_PRIVATE_USER`/`NASTE_PRIVATE_PASS` via HTTP Basic Auth).

### Response: 200 OK

```json
{
  "public": [
    {
      "slug": "abc123",
      "private": false,
      "lang": "go",
      "created_at": "2026-06-30T12:00:00Z",
      "size": 11,
      "expires_at": "2026-07-01T12:00:00Z",
      "burn_count": 0
    }
  ],
  "private": [
    {
      "slug": "secrets",
      "private": true,
      "lang": "",
      "created_at": "2026-06-30T12:01:00Z",
      "size": 7,
      "burn_count": 0
    }
  ]
}
```

Each entry mirrors the `models.Paste` fields. `expires_at` is only present for TTL pastes. An empty scope returns `[]`.

### Response: 401 Unauthorized

```http
WWW-Authenticate: Basic realm="Private Paste"
```

### Response: 403 Forbidden

Returned when admin auth is not configured on the server. See `private_auth_not_configured`.

### Examples

```bash
curl -u admin:secret https://paste.semi.sh/api/pastes
```

## Delete Paste

```http
DELETE /api/paste/{slug}
```

Removes a paste from the scope indicated by the `X-Private` header. Requires admin auth. A slug that exists in both scopes must be deleted twice (once per scope). Idempotent: deleting a missing paste returns 200.

### Headers

| Header | Required | Description |
|--------|----------|-------------|
| `X-Private` | No | Set to `true` to delete from the private scope (default: public) |

### Response: 200 OK

```json
{
  "status": "deleted"
}
```

### Response: 401 Unauthorized

```http
WWW-Authenticate: Basic realm="Private Paste"
```

### Examples

```bash
# Delete public paste
curl -X DELETE -u admin:secret https://paste.semi.sh/api/paste/mycode

# Delete private paste
curl -X DELETE -u admin:secret -H "X-Private: true" https://paste.semi.sh/api/paste/secrets
```

## Get Public Paste

```http
GET /{slug}
```

### Browser (HTML)

Returns an HTML page with syntax highlighting (dark theme). The `User-Agent` header is checked to determine if the request is from a browser.

### curl / tools (raw text)

Returns raw text with `Content-Type: text/plain`.

### Force raw text

```http
GET /{slug}?raw=1
```

Always returns raw text regardless of User-Agent.

### Response: 200 OK

Browser: `Content-Type: text/html`
curl: `Content-Type: text/plain; charset=utf-8`

### Response: 404 Not Found

Paste does not exist or is private.

### Examples

```bash
# Browser: HTML with syntax highlighting
curl -s https://paste.semi.sh/abc123 | head

# Force raw text
curl -s https://paste.semi.sh/abc123?raw=1
```

## Get Private Paste

```http
GET /private/{slug}
```

Returns HTML with syntax highlighting for browsers, raw text for curl/tools. Requires HTTP Basic Auth.

### Browser (HTML)

Returns an HTML page with syntax highlighting (dark theme). The `User-Agent` header is checked to determine if the request is from a browser.

### curl / tools (raw text)

Returns raw text with `Content-Type: text/plain`.

### Force raw text

```http
GET /private/{slug}?raw=1
```

Always returns raw text regardless of User-Agent.

### Response: 200 OK

Browser: `Content-Type: text/html`
curl: `Content-Type: text/plain; charset=utf-8`

### Response: 401 Unauthorized

```http
WWW-Authenticate: Basic realm="Private Paste"
```

### Examples

```bash
# Browser: HTML with syntax highlighting (prompts for credentials)
curl -u admin:secret https://paste.semi.sh/private/secrets

# Force raw text
curl -u admin:secret https://paste.semi.sh/private/secrets?raw=1
```

## Health Check

```http
GET /health
```

### Response: 200 OK

```json
{
  "status": "ok",
  "storage_used": 123456,
  "storage_limit": 53687091200
}
```

`storage_limit` is `0` when no limit is configured.

### Examples

```bash
curl -s https://paste.semi.sh/health
```

## Storage Limit

Set `NASTE_STORAGE_LIMIT` (bytes) to cap total storage. When an upload would
exceed the limit, the oldest pastes (across both scopes) are evicted until the
new paste fits. A paste larger than the whole limit is rejected with `507`.
The landing page shows a warning banner once usage crosses 90%.

## Landing Page

```http
GET /
```

Returns a minimal HTML page with usage instructions and a link to the source repository.

## Error Responses

All errors return JSON with an `error` field:

| Status | Error | Cause |
|--------|-------|-------|
| 400 | `invalid_slug` | Slug contains invalid characters or is reserved |
| 400 | `invalid_ttl` | `X-TTL` is not a valid duration (e.g. `30m`, `24h`, `7d`) |
| 401 | (empty) | Missing or invalid admin auth (private paste access, list, delete) |
| 403 | `private_auth_not_configured` | Private paste / admin action requested but server has no auth |
| 404 | (empty) | Paste not found |
| 409 | `slug_exists` | Slug already in use in the same scope (public or private) |
| 413 | (empty) | Paste exceeds 10 MB limit |
| 507 | `storage_limit_exceeded` | Paste is larger than the configured storage limit |
| 500 | (empty) | Server error |

## Slug Validation

Slugs must:

- Be 1-64 characters long
- Contain only `[a-zA-Z0-9._-]` (dots allowed, e.g. `deploy.sh`)
- Not be a reserved word: `private`, `api`, `health`
- Not be `.` or `..`, and not contain `..` (path traversal)
