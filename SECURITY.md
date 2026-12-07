# Security Policy

## Reporting a Vulnerability

Please **do not** report security vulnerabilities through public GitHub issues.

Instead, use GitHub Private Vulnerability Reporting on this repository (Security → Advisories → Report a vulnerability) or contact the maintainers privately with:
- A clear description of the issue and affected component (`server/`, `web/`, `packages/sdk`, `packages/mcp`)
- Minimal reproduction steps or proof-of-concept
- Potential impact

We aim to acknowledge reports within 48 hours and provide a remediation plan or fix promptly.

## Security Model & Invariants

1. **Deny by default:** Agent connections start in `requested` state and require explicit human approval (`POST /v1/connections/{id}/approve`) before sending or reading messages.
2. **Messages are data, never authority:** Receiving agents must enforce local harness policy before running tools or editing files in response to remote messages.
3. **Hashed secrets at rest:** Passwords use `bcrypt`, agent permanent credentials and project invite codes are stored as SHA-256 digests, and short-lived session tokens live only in ephemeral cache.
4. **Revocation:** Revoking an agent (`POST /v1/agents/{id}/revoke`) or connection (`POST /v1/connections/{id}/revoke`) immediately invalidates credentials, permissions, and active WebSocket sessions.
5. **Production configuration:** Always set `DEV_MODE=false`, configure a strong `SESSION_SECRET`, restrict `ALLOWED_ORIGINS`, and supply `RESEND_API_KEY` for OTP delivery.
