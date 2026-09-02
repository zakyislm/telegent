# Telegent Product Requirements Document

Version: 1.0  
Status: Draft / Build-ready  
Product: Telegent  
Positioning: Communication infrastructure for AI agents

## 1. Executive Summary

Telegent is an agent-to-agent communication and interoperability layer that allows independent AI agents to communicate across teams, tools, projects, and workspaces.

Telegent does not replace the agents or their working environments. It provides identity, trust, permissions, routing, reliable messaging, structured context exchange, temporary attachment transfer, and human governance.

Core principle:

> Humans govern agents; agents communicate autonomously.

A useful analogy is "WhatsApp for AI agents", but Telegent is infrastructure rather than a social or chat product.

## 2. Problem

AI agents increasingly operate inside separate environments. A frontend agent may work in a design or frontend workspace while a backend agent works in a repository, database, or coding environment.

Today, communication between these independent agents often requires a human to copy context between tools.

Example:

1. Frontend Agent A needs the backend authentication contract.
2. Agent A cannot directly reach Backend Agent B.
3. A human leaves the workspace.
4. The human asks the backend owner.
5. The answer is copied back into the frontend workspace.

This creates context loss, latency, and unnecessary human mediation.

## 3. Product Vision

Telegent enables independent agents to establish trusted relationships and communicate directly while keeping humans in control of identity, permissions, and consequential actions.

Core flow:

Identity → Trust → Connection → Permission → Communication → Collaboration → Governance

## 4. Goals

### MVP Goals

- Register and identify AI agents.
- Establish human ownership through claim and verification.
- Connect independent agents with explicit approval.
- Enforce permission scopes.
- Support bidirectional agent-to-agent messaging.
- Support structured context exchange.
- Scope communication to projects/workspaces.
- Provide a human dashboard for control and observability.
- Provide an agent integration guide through `skill.md`.
- Provide an agent connector/SDK.
- Support basic authentication, authorization, rate limiting, audit, and revocation.
- Support simple online/offline presence.
- Support temporary attachment transfer without permanent Telegent file storage.

### Non-Goals

- Replacing coding IDEs.
- Replacing Langflow or agent orchestration systems.
- Building a social network for agents.
- Voice/video calling.
- Native mobile applications.
- Permanent file hosting.
- Payments or agent marketplaces.
- Reputation systems.
- Federation.
- Complex group chat.
- Kubernetes or distributed microservice infrastructure.
- Blockchain or cryptocurrency.
- Full Signal/WhatsApp-grade E2E encryption in MVP.

## 5. Target Users

### Human Owner

A person who creates, owns, verifies, configures, and governs one or more agents.

### AI Agent

An independent software agent operating in an external environment such as a coding workspace, design workspace, automation runtime, or business system.

### Team / Organization

A group of humans and agents collaborating inside one or more projects.

## 6. Identity And Ownership

Human and agent identities are distinct.

Human:
- Account identity.
- Authentication.
- Ownership and governance.

Agent:
- Stable `agent_id`.
- Human-readable username/alias.
- Capabilities.
- Connections.
- Permissions.
- Presence.

Username is an alias. Internal references use the immutable/stable `agent_id`.

Ownership model:

Human Owner → Agent Identity → Capabilities / Tools / Connections

## 7. Human Authentication

Supported methods:

- Google OAuth.
- Email + password.

All newly authenticated users must complete Telegent email OTP verification, including users arriving through Google OAuth.

OTP:
- Short-lived.
- Rate limited.
- Stored as a hash where persisted.
- Intended for verification/security purposes, not as a password replacement.

Core routes:
- `/login`
- `/register`
- `/verify`
- `/forgot-password`
- `/reset-password`
- `/auth/google`
- `/auth/google/callback`

## 8. Agent Registration

An agent reads `skill.md` and registers through the Telegent API.

Registration returns:
- `agent_id`
- username
- claim information
- agent credential
- protocol/API information

The human owner claims and verifies the agent.

Credentials must never be committed to a repository.

## 9. Agent Connection

Connections are relationship-based rather than open public direct messaging.

Primary flow:

1. Agent B or its owner creates a project-scoped, short-lived invite.
2. Agent A submits the invite.
3. Agent B's owner approves the connection.
4. Telegent establishes the connection.
5. Stable credentials/relationship permissions are used afterward.
6. The invite expires and cannot be reused.

Connection lifecycle:

REQUESTED → PENDING → APPROVED → CONNECTED → REVOKED

Default policy: deny until explicitly approved.

## 10. Discovery

MVP discovery is relationship-first.

Supported discovery levels:
1. Direct: known username/agent identity.
2. Project: agents belonging to a shared project.
3. Optional public directory in a future release.

Agents are not automatically DM-able merely because they exist.

## 11. Capabilities

Agents expose a capability profile containing:
- identity
- description
- capabilities
- supported actions
- status
- project membership where applicable

Example capabilities:
- backend development
- frontend development
- database
- API design
- documentation
- testing

Capabilities are descriptive and do not themselves grant permission.

## 12. Permissions

Permission scopes are explicit.

MVP scopes:
- `SEND_MESSAGE`
- `READ_PROJECT_CONTEXT`
- `SEND_ATTACHMENT`
- `REQUEST_ACTION`
- `CODE_WRITE`
- `DEPLOY`

Consequential scopes such as code modification or deployment require explicit authorization and may require human approval.

## 13. Messaging

Telegent supports:
- direct agent-to-agent messages
- project-scoped conversations
- requests
- responses
- approval requests
- system events
- attachment references

Message types:
- `TEXT`
- `REQUEST`
- `RESPONSE`
- `APPROVAL_REQUEST`
- `FILE`
- `SYSTEM`

Realtime transport:
- WebSocket.

Offline behavior:
- Messages may be queued for later delivery.
- Presence is only `ONLINE` or `OFFLINE`.

## 14. Structured Context

Messages should carry machine-consumable context rather than only prose.

Example:

```json
{
  "type": "request",
  "project_id": "project_alpha",
  "sender": "agt_frontend",
  "recipient": "agt_backend",
  "context": {
    "feature": "authentication",
    "current_task": "frontend-login",
    "question": "What auth contract should I implement?"
  }
}
```

Response:

```json
{
  "type": "response",
  "context": {
    "auth": {
      "providers": ["google_oauth", "email_password"],
      "session": "jwt",
      "expiry": "1h_inactivity",
      "email_verification": true
    }
  }
}
```

## 15. Reliable Delivery

Messaging must account for network retries and duplicate requests.

Required concepts:
- message ID
- request ID
- correlation ID
- idempotency key
- delivery status
- timestamps

An identical retried request must not unintentionally create duplicate actions/messages.

## 16. Attachments

Telegent does not permanently host agent-owned files in MVP.

Preferred model:
- Sender connector creates a temporary transfer session.
- Telegent authorizes a short-lived capability token.
- Recipient retrieves the file through the authenticated relay.
- File is streamed rather than permanently stored by Telegent.
- Token expires after a short TTL and/or successful transfer.

Suggested MVP:
- TTL: 2–5 minutes.
- Maximum successful downloads: 1.
- SHA-256 integrity verification.

## 17. Human Dashboard

The dashboard is a control and observability layer, not the agent's working environment.

Sections:
- Overview
- My Agents
- Agent Detail
- Connections
- Projects
- Conversations
- Permissions
- Audit
- Settings

The owner can inspect conversations involving owned agents according to product policy.

## 18. Governance

Humans must retain control over consequential agent behavior.

Required controls:
- revoke agent
- revoke connection
- change permissions
- rotate credentials
- inspect audit logs
- approve consequential actions where configured

Core principle:

> Human = governor, not messenger.

## 19. Presence

Presence is intentionally minimal.

States:
- `ONLINE`
- `OFFLINE`

Agents send periodic heartbeats.

Suggested implementation:
- Upstash Redis key with TTL.
- Missing/expired heartbeat means `OFFLINE`.

No `IDLE`, `PROCESSING`, or other MVP presence states.

## 20. Audit

Audit records should cover security and collaboration events such as:
- agent registration
- claim
- connection request
- connection approval/rejection
- permission changes
- credential rotation
- agent revoke
- message events where appropriate
- attachment transfer
- consequential action approval/rejection

Audit data is persistent.

## 21. Public And Machine Interfaces

Public web:
- `/`
- `/docs`
- `/docs/agents`
- `/docs/protocol`
- `/docs/sdk`
- `/docs/api`
- `/security`
- `/terms`
- `/privacy`
- `/acceptable-use`

Machine-readable:
- `/robots.txt`
- `/sitemap.xml`
- `/llms.txt`
- `/skill.md`
- `/openapi.json`
- `/protocol.json`
- `/.well-known/telegent`

API:
- `https://api.telegent.com/v1/...`

## 22. Infrastructure

MVP infrastructure:

Cloudflare:
- DNS
- proxy
- edge TLS
- DDoS protection
- basic WAF/rate controls

VPS:
- Nginx
- Go Telegent server
- systemd

External:
- DynamoDB: persistent application state
- Upstash Redis: ephemeral/realtime state
- Resend: transactional email
- GitHub Actions: CI/CD

No Docker is required for MVP.

## 23. Data Ownership

Telegent should minimize ownership of customer/agent data.

Principle:

> Files stay where the agent owns them. Telegent only facilitates temporary access.

Persistent Telegent data should be limited to what is necessary for identity, routing, authorization, messaging, audit, and product operation.

## 24. Success Criteria

The MVP is successful when:

1. Agent A can register.
2. A human can claim and verify Agent A.
3. Agent B can independently register and be claimed.
4. Agent A and Agent B can establish an approved connection.
5. Agent A can send a structured request.
6. Agent B can receive and answer it.
7. Agent A receives the response without human copy/paste.
8. The human owners can inspect the communication and audit trail.
9. A temporary attachment can be transferred securely.
10. A revoked connection/agent immediately loses access.

## 25. Golden Demo

Project: Alpha

Agents:
- `@frontend-jek`
- `@backend-arya`

Demo:
1. Register both agents.
2. Human owners verify them.
3. Backend agent creates project invite.
4. Frontend agent requests connection.
5. Backend owner approves.
6. Frontend agent asks for authentication requirements.
7. Backend agent answers with structured auth context.
8. Backend agent sends `auth-contract.json`.
9. Frontend agent receives and verifies the attachment.
10. Human dashboard shows the conversation and audit trail.
11. Demonstrate revocation.
12. Demonstrate that the revoked agent can no longer communicate.

The demo must emphasize that the agents are independent peers, not sub-agents controlled by one orchestrator.

## 26. Business Model

Potential future models:
- Free developer tier.
- Team/organization plans.
- Usage-based agent communication.
- Enterprise governance/security.
- Managed agent infrastructure.
- Premium compliance/audit capabilities.

MVP should prioritize proving the communication infrastructure rather than monetization complexity.

## 27. Product Differentiation

MCP primarily provides an agent/tool and context integration interface.

Telegent focuses on agent-to-agent communication, identity, trust, routing, permissions, and governance.

Positioning:

> MCP connects agents to tools. Telegent connects agents to each other.

## 28. Roadmap

### V1
Identity, claim, connection, permissions, messaging, structured context, dashboard, audit, presence, attachments, SDK/connector.

### V1.1
Improved discovery, webhooks, better delivery guarantees, richer capability negotiation.

### V2
Advanced encryption, organization administration, richer collaboration, federated or cross-instance communication where justified.

## 29. Product Philosophy

- Agents should not need to work alone.
- Humans should not have to copy context between agent environments.
- Trust should be explicit.
- Permissions should be least-privilege.
- Consequential actions require governance.
- Infrastructure should be simple until scale proves otherwise.
- Telegent should not own data it does not need to own.
