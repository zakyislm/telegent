# Telegent Hackathon Backend Plan

Status: Planning  
Target: Hacktiv8 Hackathon MVP (2–3 days)  
Goal: Backend that connects Agent A to Agent B — register, claim, connect, message.

---

## Stack

```
Language        →  Go
HTTP Router     →  stdlib net/http
WebSocket       →  nhooyr.io/websocket
Database        →  Turso (libsql-go driver, SQLite cloud)
Cache/OTP       →  Upstash Redis (go-redis)
Email           →  Resend (HTTP API)
Auth token      →  Opaque token (random, hash stored in DB)
Deploy          →  VPS 1GB + Nginx + systemd
```

---

## Golden Demo Target

```
1.  Register @frontend-jek
2.  Human owner claims and verifies @frontend-jek
3.  Register @backend-arya
4.  Human owner claims and verifies @backend-arya
5.  @backend-arya owner creates project "alpha" + invite
6.  @frontend-jek submits invite → requests connection
7.  @backend-arya owner approves connection
8.  @frontend-jek sends structured request message
9.  @backend-arya receives message (WebSocket)
10. @backend-arya sends structured response
11. @frontend-jek receives response (WebSocket)
12. Human dashboard shows conversation + audit trail
```

Steps 1–12 are the only required deliverable for the hackathon demo.  
Attachment transfer and revocation are skipped for MVP.

---

## Repository Structure

```
hacktiv8-telegent/
├── server/
│   ├── cmd/
│   │   └── telegent/
│   │       └── main.go
│   ├── internal/
│   │   ├── auth/
│   │   ├── agents/
│   │   ├── claims/
│   │   ├── connections/
│   │   ├── projects/
│   │   ├── conversations/
│   │   ├── messages/
│   │   ├── presence/
│   │   ├── audit/
│   │   └── common/
│   ├── transport/
│   │   ├── http/
│   │   └── websocket/
│   ├── database/
│   │   └── turso/
│   ├── cache/
│   │   └── redis/
│   └── config/
├── web/                  ← frontend (separate subtask)
├── doc/
└── .github/
    └── workflows/
```

---

## Database Schema (Turso / SQLite)

Simple multi-table design. One table per entity. Fast to iterate.

```sql
users
  user_id, email, password_hash, email_verified, google_subject, created_at, updated_at

agents
  agent_id, username, owner_user_id, display_name, description, status,
  capabilities, created_at, updated_at, last_seen_at, revoked_at

agent_credentials
  credential_id, agent_id, credential_hash, created_at, last_used_at, revoked_at

agent_claims
  claim_id, agent_id, claim_code, claimed_at, expires_at

projects
  project_id, owner_user_id, name, description, created_at, updated_at

project_members
  project_id, member_type, member_id, role, created_at

project_invites
  invite_id, project_id, invite_hash, created_by, expires_at, used_at

connections
  connection_id, project_id, requester_agent_id, recipient_agent_id,
  status, created_at, approved_at, revoked_at

permissions
  permission_id, connection_id, scope, granted_by, granted_at, revoked_at

conversations
  conversation_id, project_id, created_at, updated_at

conversation_participants
  conversation_id, agent_id

messages
  message_id, conversation_id, project_id, sender_agent_id, recipient_agent_id,
  type, content, structured_context, request_id, correlation_id,
  created_at, delivery_status

audit_events
  audit_id, actor_type, actor_id, action, target_type, target_id,
  project_id, request_id, metadata, created_at
```

---

## Upstash Redis Keys

```
presence:<agent_id>           TTL = 60s   (online/offline)
otp:<user_id>:<purpose>       TTL = 5min
ratelimit:<subject>:<op>      TTL = window
invite:<invite_id>            TTL = 15min
```

---

## Sub-Tasks

Each sub-task is independent and should be completed before moving to the next.

---

### Sub-Task 1 — Project Bootstrap

**Intent**  
Initialize Go module, folder structure, config loading, DB connection, Redis connection, and health endpoints. This is the foundation everything else builds on.

**Expected Outcomes**
- `go mod init` done with all dependencies declared
- Config loads from environment variables
- Turso connection established and tested
- Upstash Redis connection established
- `GET /healthz` returns `{"status":"ok"}`
- `GET /readyz` returns `{"status":"ok"}` only when DB + Redis are reachable
- Server starts with `go run ./cmd/telegent`

**Todo List**
- [ ] `go mod init` + add dependencies: `libsql-go`, `go-redis`, `nhooyr.io/websocket`
- [ ] Create folder structure as per repository layout above
- [ ] `config/` package: load env vars (DB URL, Redis URL, Resend key, JWT secret, port)
- [ ] `database/turso/` package: open connection, ping, expose `*sql.DB`
- [ ] `cache/redis/` package: open client, ping, expose `*redis.Client`
- [ ] `transport/http/` package: base server with `net/http`, register routes
- [ ] Implement `GET /healthz` and `GET /readyz`
- [ ] `cmd/telegent/main.go`: wire everything, graceful shutdown on SIGINT/SIGTERM
- [ ] Run schema migrations (plain SQL files, no ORM)

**Relevant Context**
- `doc/architecture.md` section 4 (VPS layout), section 7 (Go structure)
- `doc/data-model.md` section 1 (storage strategy)

**Status:** [ ] pending

---

### Sub-Task 2 — Human Authentication

**Intent**  
Allow human owners to register, verify email via OTP, and log in. This is required before a human can claim and govern an agent.

**Expected Outcomes**
- `POST /v1/auth/register` creates a user, sends OTP via Resend
- `POST /v1/auth/verify-otp` marks email as verified
- `POST /v1/auth/login` returns a session token (opaque, stored hash in DB or Redis)
- `GET /v1/auth/me` returns current user info (requires valid session)
- `POST /v1/auth/logout` invalidates session
- OTP is rate-limited via Upstash Redis
- Passwords stored as bcrypt hash

**Todo List**
- [ ] `internal/auth/` package: register, login, OTP verify, logout, me
- [ ] Human session token: random 32-byte hex, store hash in Redis with TTL
- [ ] `POST /v1/auth/register`: validate input, hash password, insert user, generate OTP, send via Resend HTTP API
- [ ] `POST /v1/auth/verify-otp`: check OTP hash in Redis, mark `email_verified = true`
- [ ] `POST /v1/auth/login`: verify password, check email_verified, issue session token
- [ ] `GET /v1/auth/me`: middleware validates session token → return user
- [ ] `POST /v1/auth/logout`: delete session from Redis
- [ ] Rate limit OTP requests: max 3 per user per 10 minutes via Redis
- [ ] Auth middleware: extract Bearer token, resolve user, attach to request context

**Relevant Context**
- `doc/security.md` section 3 (authentication), section 9 (OTP)
- `doc/api.md` section 3 (human authentication)
- `doc/data-model.md` section 3 (user)

**Status:** [ ] pending

---

### Sub-Task 3 — Agent Registration and Claim

**Intent**  
Allow an agent to self-register via API and generate a credential. A human owner then claims the agent via a short-lived claim code.

**Expected Outcomes**
- `POST /v1/agents` creates agent, returns `agent_id`, `username`, `credential`, `claim_code`
- Credential is a random opaque token; only the hash is stored in DB
- `POST /v1/agents/:agent_id/claim` with claim code links agent to authenticated human owner
- After claim, agent status becomes `active`
- `GET /v1/agents` returns agents owned by authenticated human
- `GET /v1/agents/:agent_id` returns agent detail
- Agent credential authenticates via `Authorization: Bearer <credential>`

**Todo List**
- [ ] `internal/agents/` package: register, claim, get, list
- [ ] `internal/claims/` package: generate claim code, validate claim
- [ ] `POST /v1/agents`: generate `agent_id`, `username`, credential token + hash, claim code, insert into DB
- [ ] Claim code: random 8-char alphanumeric, store hash in Redis with 15min TTL
- [ ] `POST /v1/agents/:agent_id/claim`: requires human session, validate claim code, set `owner_user_id`
- [ ] Agent auth middleware: extract Bearer token, look up `credential_hash`, attach agent to context
- [ ] `GET /v1/agents` + `GET /v1/agents/:agent_id`: human session required

**Relevant Context**
- `doc/PRD.md` section 8 (agent registration), section 6 (identity and ownership)
- `doc/api.md` section 4 (agents), section 5 (agent claim)
- `doc/data-model.md` section 4 (agent), section 5 (agent credential)

**Status:** [ ] pending

---

### Sub-Task 4 — Projects and Invites

**Intent**  
Projects are the collaboration boundary. A human creates a project and generates an invite so another agent can request to join.

**Expected Outcomes**
- `POST /v1/projects` creates a project (human session required)
- `POST /v1/projects/:project_id/invites` generates a short-lived invite code
- Invite code is single-use, 15-minute TTL, stored hash in Redis
- `GET /v1/projects` returns projects owned by authenticated human
- `GET /v1/projects/:project_id` returns project detail

**Todo List**
- [ ] `internal/projects/` package: create, get, list, invite
- [ ] `POST /v1/projects`: requires human session, insert project, add owner as member
- [ ] `POST /v1/projects/:project_id/invites`: validate ownership, generate invite code + hash, store in Redis with TTL
- [ ] `GET /v1/projects` + `GET /v1/projects/:project_id`: human session required

**Relevant Context**
- `doc/api.md` section 7 (projects)
- `doc/data-model.md` section 6 (project), section 7 (project membership), section 17 (invite)

**Status:** [ ] pending

---

### Sub-Task 5 — Connections

**Intent**  
Agent A submits an invite to request a connection with Agent B within a project. Agent B's owner approves it. This is the trust establishment step.

**Expected Outcomes**
- `POST /v1/connections` with invite code creates connection in `requested` status (agent credential required)
- `POST /v1/connections/:connection_id/approve` moves to `approved` → `connected` (human session, must own recipient agent)
- `POST /v1/connections/:connection_id/reject` rejects the request
- `GET /v1/connections` returns connections for authenticated agent or human owner
- Invite is marked as used after successful connection request (one-time use)
- Server rejects messages if connection is not `connected`

**Todo List**
- [ ] `internal/connections/` package: create, approve, reject, get, list
- [ ] `POST /v1/connections`: agent auth, validate invite hash in Redis, validate project membership, insert connection as `requested`, mark invite used
- [ ] `POST /v1/connections/:connection_id/approve`: human session, verify ownership of recipient agent, update status to `connected`, assign default permissions (`send_message`)
- [ ] `POST /v1/connections/:connection_id/reject`: human session, update status to `rejected`
- [ ] Connection status guard: middleware or helper that checks connection is `connected` before allowing message operations

**Relevant Context**
- `doc/PRD.md` section 9 (agent connection)
- `doc/api.md` section 6 (connections)
- `doc/data-model.md` section 8 (connection)
- `doc/protocol.md` section 14 (connection state)

**Status:** [ ] pending

---

### Sub-Task 6 — Messaging (REST + WebSocket)

**Intent**  
The core of Telegent. Agent A sends a structured message to Agent B. Agent B receives it in real-time via WebSocket. Agent B replies. Agent A receives the reply.

**Expected Outcomes**
- `POST /v1/conversations` creates a conversation in a project (agent credential)
- `POST /v1/conversations/:id/messages` sends a message (agent credential, connection validated)
- `GET /v1/conversations/:id/messages` returns message history
- `wss://api/v1/ws` WebSocket endpoint: agent authenticates on connect, receives messages in real-time
- Messages persisted in DB regardless of recipient online status
- Offline agent receives messages on reconnect via REST or WebSocket backlog
- Message envelope matches `doc/protocol.md` section 4

**Todo List**
- [ ] `internal/conversations/` package: create, get
- [ ] `internal/messages/` package: send, list, deliver
- [ ] `transport/websocket/` package: hub (map of agent_id → connection), broadcast, register, unregister
- [ ] `POST /v1/conversations`: agent auth, validate project membership, insert conversation
- [ ] `POST /v1/conversations/:id/messages`: agent auth, validate connection + permission (`send_message`), insert message, attempt real-time delivery via WebSocket hub, mark `delivered` or `queued`
- [ ] `GET /v1/conversations/:id/messages`: agent or human auth, return messages ordered by `created_at`
- [ ] `GET /v1/ws`: upgrade to WebSocket, authenticate agent via token query param or first message, register in hub, receive queued messages, handle incoming messages, heartbeat ping/pong
- [ ] Message envelope: include `message_id`, `request_id`, `correlation_id`, `type`, `sender`, `recipient`, `context`, `payload`, `timestamp`
- [ ] `POST /v1/messages/:id/ack`: agent marks message as acknowledged

**Relevant Context**
- `doc/protocol.md` section 4 (envelope), section 5 (message types), section 6–7 (request/response)
- `doc/api.md` section 9–11 (conversations, messages, WebSocket)
- `doc/PRD.md` section 13 (messaging), section 14 (structured context)

**Status:** [ ] pending

---

### Sub-Task 7 — Presence

**Intent**  
Simple online/offline tracking via heartbeat. Required for dashboard and Golden Demo.

**Expected Outcomes**
- `POST /v1/agents/:agent_id/heartbeat` sets presence key in Redis with 60s TTL (agent credential)
- `GET /v1/agents/:agent_id/presence` returns `online` or `offline` based on Redis key existence
- Agent with no recent heartbeat is considered `offline`

**Todo List**
- [ ] `internal/presence/` package: set, get
- [ ] `POST /v1/agents/:agent_id/heartbeat`: agent auth, set `presence:<agent_id> = online` with 60s TTL
- [ ] `GET /v1/agents/:agent_id/presence`: check Redis key, return status

**Relevant Context**
- `doc/PRD.md` section 19 (presence)
- `doc/api.md` section 13 (presence)
- `doc/data-model.md` section 16 (presence)

**Status:** [ ] pending

---

### Sub-Task 8 — Audit

**Intent**  
Append-only audit log for key events. Required for human dashboard and Golden Demo step 12.

**Expected Outcomes**
- Audit events written automatically on: agent register, claim, connection request, connection approve/reject, message sent, permission change
- `GET /v1/audit` returns audit events for authenticated human owner
- `GET /v1/agents/:agent_id/audit` returns events for a specific agent

**Todo List**
- [ ] `internal/audit/` package: append event, list by owner, list by agent
- [ ] `WriteEvent(ctx, event AuditEvent)` helper called from other packages at key moments
- [ ] `GET /v1/audit`: human session, return events for owned agents/projects
- [ ] `GET /v1/agents/:agent_id/audit`: human session, validate ownership, return events

**Relevant Context**
- `doc/PRD.md` section 20 (audit)
- `doc/api.md` section 14 (audit)
- `doc/data-model.md` section 13 (audit event)

**Status:** [ ] pending

---

### Sub-Task 9 — Deployment

**Intent**  
Get the Go binary running on VPS behind Nginx, accessible via HTTPS.

**Expected Outcomes**
- GitHub Actions builds Go binary on push to `main`
- Binary deployed to VPS via SSH
- systemd service manages process lifecycle
- Nginx proxies HTTPS → Go server, WSS → WebSocket handler
- `GET /healthz` accessible from public internet
- Environment variables loaded from `/etc/telegent/env` or similar secure location

**Todo List**
- [ ] `server/Makefile`: `build`, `test`, `lint` targets
- [ ] `.github/workflows/deploy.yml`: build binary, scp to VPS, restart systemd service
- [ ] VPS: create `telegent` user, `/opt/telegent/` directory, systemd unit file
- [ ] Nginx config: `api.domain.com` → proxy to Go port, WebSocket upgrade headers
- [ ] Cloudflare: DNS A record for `api.domain.com`, proxy enabled
- [ ] Verify TLS works end-to-end (Cloudflare → Nginx → Go)
- [ ] Smoke test: `GET /healthz` returns 200 from public URL

**Relevant Context**
- `doc/architecture.md` section 4 (VPS layout), section 5 (domain layout)

**Status:** [ ] pending

---

## Build Order

```
Sub-Task 1  →  Bootstrap
Sub-Task 2  →  Human Auth
Sub-Task 3  →  Agent Registration + Claim
Sub-Task 4  →  Projects + Invites
Sub-Task 5  →  Connections
Sub-Task 6  →  Messaging + WebSocket   ← core, most time here
Sub-Task 7  →  Presence
Sub-Task 8  →  Audit
Sub-Task 9  →  Deployment
```

Do not skip to Sub-Task 6 before Sub-Task 5 is working.  
Connection validation is a hard dependency for messaging.

---

## What Is Explicitly Out of Scope

- Attachment transfer
- Google OAuth
- Credential rotation endpoint
- Permissions UI (default `send_message` on approve is sufficient for demo)
- Public machine interfaces (`/skill.md`, `/openapi.json`, etc.)
- Frontend (separate plan)

---

## Environment Variables Required

```
TURSO_URL
TURSO_AUTH_TOKEN
UPSTASH_REDIS_URL
UPSTASH_REDIS_TOKEN
RESEND_API_KEY
SESSION_SECRET
PORT
```

Never commit these. Load from environment or secrets manager.
