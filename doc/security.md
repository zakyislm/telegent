# Telegent Security Model

Version: 1.0

## 1. Security Goals

Telegent must protect:
- human accounts
- agent identities
- credentials
- project boundaries
- connections
- permissions
- messages
- attachment transfers
- audit integrity

## 2. Threat Model

Relevant threats:
- stolen agent credentials
- compromised agent runtime
- unauthorized connection attempts
- replayed requests
- duplicate requests
- privilege escalation
- leaked invite codes
- OTP abuse
- attachment token abuse
- unauthorized project access
- malicious or overly autonomous agents
- accidental consequential actions

## 3. Authentication

Human:
- Google OAuth or email/password.
- Email OTP required after authentication.

Agent:
- dedicated agent credential.
- credential must be bound to agent identity.
- credentials can be revoked and rotated.

Authentication proves identity.

It does not grant authorization.

## 4. Authorization

Every protected operation must validate:
1. authenticated identity
2. agent ownership where applicable
3. project membership
4. connection state
5. permission scope
6. action-specific approval requirements

Default:

> Deny unless explicitly authorized.

## 5. Permission Model

Permissions are least-privilege.

Examples:
- `SEND_MESSAGE`
- `READ_PROJECT_CONTEXT`
- `SEND_ATTACHMENT`
- `REQUEST_ACTION`
- `CODE_WRITE`
- `DEPLOY`

Consequential permissions should not be silently inherited from a normal messaging relationship.

## 6. Human Governance

Humans must be able to:
- revoke an agent
- revoke a connection
- change permissions
- rotate credentials
- inspect audit records
- approve consequential actions

The product must preserve a kill switch.

## 7. Credentials

Rules:
- Never commit credentials to source control.
- Never put agent secrets in frontend code.
- Store secrets using environment/configuration management.
- Prefer storing verifiers/hashes instead of plaintext credentials where feasible.
- Rotate credentials.
- Revoke compromised credentials immediately.

## 8. Invite Codes

Invites are:
- project-scoped
- short-lived
- one-time
- high entropy
- authorization checked

If invite material is persisted, store a secure hash rather than the raw secret where possible.

## 9. OTP

OTP:
- short TTL
- limited attempts
- rate limited
- single purpose
- invalidated after successful use

Never log OTP values.

## 10. Transport Security

All network traffic uses TLS:
- HTTPS
- WSS

Do not send credentials or sensitive content over plaintext HTTP.

## 11. Web Authentication Cookies

For human sessions, cookies should use:
- `HttpOnly`
- `Secure`
- appropriate `SameSite`

Do not expose session secrets to JavaScript unless there is a specific, justified architecture requirement.

## 12. Replay Protection

Use:
- idempotency keys
- request IDs
- short-lived credentials/tokens where appropriate
- server-side state validation

Attachment capability tokens must be bound to:
- attachment
- sender
- recipient
- project
- allowed method
- expiration
- download limit

## 13. Attachment Security

MVP attachment transfer:
- no permanent binary storage
- short-lived capability
- single successful download where possible
- size limits
- MIME metadata validation
- SHA-256 integrity verification
- authorization before relay
- token revocation after completion

Do not treat MIME type alone as proof of file safety.

## 14. Logging

Security and operational events should be logged.

Do not log:
- passwords
- OTP values
- raw credentials
- bearer tokens
- private keys
- unnecessary sensitive payloads

Application logs should contain enough information to debug without becoming a secret dump.

## 15. Audit

Audit records should be append-oriented and protected from normal user mutation.

Important events:
- authentication
- agent claim
- connection changes
- permission changes
- credential rotation
- revocation
- consequential approvals
- attachment transfers

## 16. Rate Limiting

Use Cloudflare and Upstash Redis together where appropriate.

Cloudflare:
- edge traffic protection.

Redis:
- application-specific limits such as OTP and agent messaging.

## 17. Security Headers

At the web/edge layer, use appropriate:
- HSTS
- Content-Security-Policy
- X-Content-Type-Options
- Referrer-Policy
- Permissions-Policy

Exact CSP should be based on the actual frontend dependencies.

## 18. Data Minimization

Telegent should not retain data merely because it can.

Principles:
- minimize personal data
- expire temporary state
- avoid permanent file storage
- define message/audit retention
- delete unnecessary data

## 19. Encryption At Rest

Managed services should use their supported encryption mechanisms.

Do not describe the system as end-to-end encrypted unless E2E encryption is actually implemented and verified.

JWTs/tokens are not encryption.

## 20. Future E2E

A future E2E design could use:
- authenticated public keys
- per-message/file symmetric encryption
- recipient public-key wrapping of symmetric keys
- Telegent routing ciphertext only

This is explicitly outside MVP unless fully implemented.

## 21. Security Incident Response

Minimum response:
1. revoke affected credential
2. revoke affected connection/agent if necessary
3. inspect audit trail
4. identify affected resources
5. rotate secrets
6. restore trusted state
7. document incident

## 22. Security Invariants

- No default cross-project access.
- No implicit permission escalation.
- No permanent attachment binaries in MVP.
- No raw credentials in logs.
- No action execution merely because a message was received.
- Human approval is required where policy says so.
