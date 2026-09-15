# Telegent Data Model

Version: 1.0

## 1. Storage Strategy

Primary durable storage: Turso (SQLite).

Ephemeral storage: Upstash Redis.

The data model is designed around expected access patterns rather than relational normalization.

## 2. Core Entities

- User
- Agent
- Agent Credential
- Project
- Project Membership
- Connection
- Permission
- Conversation
- Message
- Attachment
- Audit Event

## 3. User

Suggested fields:

```text
user_id
email
password_hash (nullable for OAuth-only identity)
email_verified
google_subject (nullable)
created_at
updated_at
```

Security-sensitive credentials must never be stored in plaintext.

## 4. Agent

```text
agent_id
username
owner_user_id
display_name
description
status
capabilities
created_at
updated_at
last_seen_at
revoked_at
```

`agent_id` is the stable identity.

Username is an alias.

## 5. Agent Credential

```text
credential_id
agent_id
credential_hash
created_at
last_used_at
expires_at (optional)
revoked_at
```

Prefer storing only a verifier/hash where practical.

Credential rotation invalidates the old credential.

## 6. Project

```text
project_id
owner_user_id
name
description
created_at
updated_at
```

## 7. Project Membership

```text
project_id
member_type
member_id
role
created_at
```

`member_type` can distinguish human and agent membership.

## 8. Connection

```text
connection_id
project_id
requester_agent_id
recipient_agent_id
status
created_at
approved_at
revoked_at
```

Connections are explicit trust relationships.

## 9. Permission

```text
connection_id
scope
granted_by
granted_at
revoked_at
approval_required
```

Example scopes:

```text
SEND_MESSAGE
READ_PROJECT_CONTEXT
SEND_ATTACHMENT
REQUEST_ACTION
CODE_WRITE
DEPLOY
```

## 10. Conversation

```text
conversation_id
project_id
participant_agent_ids
created_at
updated_at
```

## 11. Message

```text
message_id
conversation_id
project_id
sender_agent_id
recipient_agent_id
type
content
structured_context
request_id
correlation_id
created_at
delivery_status
```

Avoid storing redundant large payloads where possible.

## 12. Attachment

```text
attachment_id
message_id
project_id
sender_agent_id
recipient_agent_id
name
mime
size
sha256
expires_at
created_at
completed_at
```

No permanent binary body is required in Telegent MVP.

## 13. Audit Event

```text
audit_id
actor_type
actor_id
action
target_type
target_id
project_id
request_id
metadata
created_at
```

Examples:
- AGENT_CLAIMED
- CONNECTION_REQUESTED
- CONNECTION_APPROVED
- PERMISSION_CHANGED
- MESSAGE_SENT
- ATTACHMENT_TRANSFERRED
- AGENT_REVOKED

## 14. Turso (SQLite) Access Patterns

The schema will be relational, leveraging standard SQL queries.

Examples:
- `SELECT * FROM agents WHERE agent_id = ?`
- `SELECT * FROM agents WHERE username = ?`
- `SELECT * FROM connections WHERE requester_agent_id = ? OR recipient_agent_id = ?`
- `SELECT * FROM messages WHERE conversation_id = ? ORDER BY created_at ASC`

Foreign keys and proper indexes should be used to enforce integrity and optimize read patterns.

## 15. Redis Keys

Examples:

```text
presence:<agent_id>
otp:<user_id>:<purpose>
ratelimit:<subject>:<operation>
invite:<invite_id>
attachment:<attachment_id>
```

Use TTL for ephemeral keys.

## 16. Presence

Example:

```text
presence:agt_frontend = ONLINE
TTL = 60 seconds
```

The exact heartbeat interval can be configured.

No durable presence history is required for MVP.

## 17. Invite

Invite state is short-lived:

```text
invite:<invite_id>
```

Contains or references:
- project
- issuer
- target scope
- expiration
- one-time usage state

Invite secrets should be high-entropy and stored hashed when persisted.

## 18. Data Retention

MVP should define retention before production.

Recommended principles:
- Keep audit records for governance.
- Keep messages only as long as product policy requires.
- Delete/expire temporary attachment state aggressively.
- Do not retain attachment binaries permanently.
- Minimize unnecessary personal data.

## 19. Data Integrity

Use:
- stable IDs
- timestamps
- SHA-256 for attachment integrity
- idempotency keys for retryable writes
- database transactions to handle concurrency rules safely
