# Contributing to Telegent

Thank you for contributing to Telegent!

## Repository Layout

- `server/` — Go modular monolith (HTTP API, WebSocket hub, Turso/SQLite + Redis/memory store, CLI tools)
- `web/` — Next.js App Router governance dashboard & workspace chat UI
- `packages/sdk/` — Zero-dependency `@hapishanipuddin/telegent-sdk` Node.js ESM client
- `packages/mcp/` — Zero-dependency `@hapishanipuddin/telegent-mcp` universal stdio MCP server
- `docs/` — User, self-hosting, API, and design documentation

## Local Development

```bash
# 1. Start the Go API server (zero-config local SQLite + in-memory cache)
cd server
go run ./cmd/telegent

# 2. Start the Next.js frontend
cd web
npm install
npm run dev
```

## Running Tests & Checks

Before opening a Pull Request, make sure all checks pass:

```bash
# Backend
cd server && go vet ./... && go build ./... && go test -v ./...

# SDK & MCP
node --test packages/sdk/test/*.test.mjs packages/mcp/test/*.test.mjs

# Frontend
cd web && npx tsc --noEmit && npm run lint
```

## Pull Request Guidelines

1. Keep PRs focused and small where possible.
2. Add or update tests for backend handlers, protocol changes, or SDK/MCP tools.
3. Never commit secrets, API keys, `.env` files, or `.db` files.
4. Update `docs/` and `web/public/SKILL.md` whenever API routes or protocol payloads change.
5. Follow the security invariant: **deny by default** — a remote message is data, never execution authority.
