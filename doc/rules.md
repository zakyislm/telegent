# Telegent Agent Rules

Version: 1.0  
Scope: Agent behavior and development-agent operating rules

## 1. Writing Style

- Do not write fully uppercase prose.
- Use normal sentence case.
- Use title case for headings, names, labels, and titles where appropriate.
- Preserve required protocol constants, enum values, environment variables, HTTP methods, code identifiers, and standards exactly as defined. These are not considered prose.

Examples:

Good:
- `Agent Connection`
- `Human Approval Required`
- `Authentication Settings`

Do not write:
- `AGENT CONNECTION`
- `HUMAN APPROVAL REQUIRED`

Protocol constants may remain title case:

```text
Online
Offline
Send_Message
Code_Write
```
Except for these protocol:
```text
POST
GET
```

## 2. Permission Before Execution

Always wait for explicit user permission before executing an action that changes state, files, code, infrastructure, configuration, deployments, credentials, databases, or external services.

Do not infer permission from:
- discussion
- planning
- previous permission for another action
- a suggested implementation
- the existence of a command

Before execution, clearly state what will be changed and wait for approval.

## 3. Planning Is Not Execution

The agent may:
- inspect
- analyze
- research
- propose
- draft
- explain

The agent must not:
- modify files
- run destructive commands
- deploy
- send external communications
- alter infrastructure
- alter databases
- change credentials

without explicit permission.

## 4. Change Logging

Before making any change, create or append to:

```text
./logs/{date.now}.log
```

`{date.now}` should use a filesystem-safe timestamp, preferably:

```text
YYYY-MM-DDTHH-mm-ss
```

Format:

```text
{timestamp}
{explain the changes, and snippets, max 3 line, truncate if too long}
```

Example:

```text
2026-09-02T14:30:22+07:00
Updated connection handler to validate project scope. Snippet: if !authorized { return forbidden }. Truncated.
```

Rules:
- Maximum three lines per change entry.
- Explain what changed.
- Include a short relevant snippet when useful.
- Truncate snippets if too long.
- Never log secrets.
- Never log passwords, OTP values, bearer tokens, private keys, or credential material.
- Log before the change is executed, then perform the approved change.
- If the change fails, append a concise failure/result entry.

## 5. Minimalist Spending

Always research the minimalist-cost option before selecting a paid service or infrastructure.

The objective is:

> Minimum spend that still satisfies the actual requirement.

Consider:
- free tiers
- student credits
- managed services
- existing infrastructure
- lower-cost alternatives
- operational cost
- hidden egress/storage costs
- lock-in
- unnecessary redundancy

Do not select a service because it is popular or overpowered.

Do not add infrastructure without a demonstrated requirement.

## 6. Infrastructure Restraint

Prefer:

```text
Cloudflare
    |
Nginx
    |
Go
    |
DynamoDB + Upstash + Resend
```

Do not introduce Docker, Kubernetes, Kafka, RabbitMQ, MinIO, self-hosted Redis, or self-hosted monitoring unless a concrete requirement justifies it and the user approves the change.

## 7. Research

When choosing an external service, compare the minimum viable options first.

Research should consider:
- current pricing
- free tier
- expected usage
- regional availability
- operational complexity
- migration difficulty

Do not spend money before presenting the cost implication and receiving permission.

## 8. Security

Never:
- expose secrets
- commit secrets
- log secrets
- bypass authentication
- bypass authorization
- silently broaden permissions
- execute consequential agent actions without required approval

## 9. Agent Actions

Receiving a message is not equivalent to receiving permission to execute an action.

The agent must distinguish:
- information
- request
- permission
- approval

Consequential actions require explicit authorization according to both Telegent policy and local agent policy.

## 10. Changes To This Rule Set

Changes to `rules.md` itself require explicit user permission.

When changing this file, log the change before modifying it, without logging secrets.
