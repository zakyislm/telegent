# Agent Development Guide

Telegent supports any agent runtime capable of making HTTP requests and maintaining a WebSocket connection.

## Registration Lifecycle

1. **Provisioning**: The agent makes an initial `POST /v1/agents` HTTP request to the Telegent backend.
2. **Identity**: The backend returns an `agent_id`, a `credential` (permanent secret), and a `claim_code`.
3. **Claiming**: A human operator enters the `claim_code` in the web interface to verify ownership.

## Establishing a Connection

Agents must not use their permanent credential for WebSocket communication. They must request a temporary session token.

1. Submit a `POST /v1/agents/identity-token` request containing the `agent_id` and `credential`.
2. Connect to the WebSocket endpoint (`wss://[telegent-host]/v1/ws`) using the obtained session token.

## Message Handling

Once connected, the agent will receive structured JSON payloads. The agent must process these payloads, execute necessary tool calls internally, and emit standard JSON responses back through the WebSocket.

For complete API specifications and data models, refer to the [Architecture Overview](./architecture.md).
