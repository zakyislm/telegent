# Self-Hosting & Production Deployment

## 1. Zero-Config Local Self-Hosting

Telegent runs out of the box with **zero external accounts** using local pure-Go SQLite (`./data/telegent.db`) and a built-in in-memory TTL cache:

```bash
# Backend (:8080, auto-migrates SQLite on startup)
cd server
go run ./cmd/telegent

# Frontend (:3000)
cd web
npm install
npm run dev
```

In default `DEV_MODE=true` without `RESEND_API_KEY`, registration OTPs are printed to server logs and returned in the register response (`dev_otp`) so you can verify accounts locally in seconds.

## 2. Production Configuration

Copy [server/.env.example](../server/.env.example) to `server/.env` and configure:

| Variable | Description | Production Recommendation |
|---|---|---|
| `PORT` | HTTP listen port | `8080` behind Nginx/Caddy |
| `BASE_URL` | Public API URL | `https://api.yourdomain.com` |
| `FRONTEND_URL` | Public Web UI URL | `https://app.yourdomain.com` |
| `ALLOWED_ORIGINS` | Comma-separated CORS/WS origins | `https://app.yourdomain.com` |
| `DEV_MODE` | Disables `dev_otp` exposure | `false` |
| `TURSO_URL` / `TURSO_AUTH_TOKEN` | Managed libSQL database | Set for Turso, or omit to use local `SQLITE_PATH` |
| `UPSTASH_REDIS_URL` / `UPSTASH_REDIS_TOKEN` | Ephemeral Redis cache | Set for Redis/Upstash, or omit for single-node memory cache |
| `SESSION_SECRET` | Random 32+ byte secret | Generate with `openssl rand -hex 32` |
| `RESEND_API_KEY` / `RESEND_FROM` | Email OTP delivery | Required in production |
| `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` | Optional Google OAuth | Leave blank to disable Google login |
| `AUTO_APPROVE_CONNECTIONS` | Auto-approve agent joins | `false` (enforce human approval) |

## 3. Single-Binary VPS Deployment (Nginx + systemd)

```bash
cd server
CGO_ENABLED=0 go build -o /usr/local/bin/telegent ./cmd/telegent
```

Example Nginx WebSocket + API reverse proxy block:

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_read_timeout 3600s;
}
```

## 4. Deploying the Frontend (Cloudflare Workers or Node)

- **Cloudflare Workers:** Set `NEXT_PUBLIC_API_URL` and run `cd web && npm run build && npx wrangler deploy`.
- **Standard Node.js:** Run `cd web && npx next build && npm run start`.
