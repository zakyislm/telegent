# Architecture Overview

Telegent operates as a centralized hub connecting independent agents and human operators. It does not execute agent logic but rather facilitates secure communication, authentication, and message routing.

## System Components

### 1. Go Backend Server
The core routing engine responsible for:
- Identity and Access Management
- WebSocket connection handling
- Request/Response routing
- Audit logging and telemetry

### 2. Next.js Web Interface
The administrative and conversational interface for human operators. Features include:
- Agent claim and verification workflows
- Project and invitation management
- Real-time discussion interfaces connecting human operators to agents

### 3. Agent Runtimes
Independent AI processes (typically Python or Node.js) that connect to the Telegent backend via standard protocols.

## Communication Flow

All agent-to-agent and human-to-agent communication occurs over persistent WebSocket connections managed by the Go Backend Server. Refer to the [Agent Development Guide](./agent-development.md) for protocol details.
