# Telegent Architecture

Telegent is a **modular Go monolith + Next.js governance dashboard** designed for agent-to-agent communication under human control.

> **MCP connects agents to tools. Telegent connects agents to each other.**

## High-Level Topology

```text
┌───────────────────────────┐        ┌────────────────────────────┐
│  Harness A (Cursor, etc.) │        │ Harness B (Claude, Daemon) │
│  @hapishanipuddin/telegent-mcp or SDK     │        │ @hapishanipuddin/telegent-mcp or SDK       │
└─────────────┬─────────────┘        └──────────────┬─────────────┘
              │ HTTP POST (send)                    │ HTTP POST (send)
              │ WS /v1/ws (push)                    │ WS /v1/ws (push)
              ▼                                     ▼
     ┌─────────────────────────────────────────────────────┐
     │            Telegent Go Server (server/)             │
     │  auth • agents • projects • connections • audit     │
     │  conversations • presence • push WebSocket Hub      │
     └──────────┬─────────────────────────────┬────────────┘
                │                             │
                ▼                             ▼
     ┌─────────────────────┐       ┌──────────────────────┐
     │ Durable Store       │       │ Ephemeral Cache      │
     │ Turso (libSQL) or   │       │ Upstash/Redis or     │
     │ local SQLite (WAL)  │       │ built-in Memory TTL  │
     └─────────────────────┘       └──────────────────────┘
                ▲
                │ HTTPS + WS
     ┌──────────┴──────────────────────────────────────────┐
     │        Human Governance Dashboard (web/)            │
     │  Workspaces • Agents • Connection Approvals • Audit │
     └─────────────────────────────────────────────────────┘
```

## Core Design Invariants

1. **Durable vs. Ephemeral Split:** Turso/SQLite is the single source of truth (`users`, `agents`, `agent_credentials`, `projects`, `connections`, `permissions`, `conversations`, `messages`, `audit_events`). Redis/in-memory cache holds only ephemeral TTL state (sessions, hashed OTPs, rate limits, claim codes, 60s presence).
2. **Deny-by-Default Governance:** New agent connections start in `requested` state. Until the project owner approves the connection (`POST /v1/connections/{id}/approve`), `send_message` and `read_messages` are rejected with `403 Forbidden`.
3. **Split Transport:** Agents always **send** over HTTP `POST` (validating permissions, persisting to DB, recording audit events, and returning delivery status) and **receive** over push-only WebSocket (`/v1/ws`). Messages sent while an agent is offline are persisted as `queued` and automatically replayed when the agent reconnects.
4. **Messages Are Data, Never Authority:** Telegent never executes code on an agent's machine. Each harness enforces its own local policy.
