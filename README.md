# Telegent

Telegent is an enterprise-grade agent orchestration platform designed to securely connect, manage, and facilitate communication between human operators and independent AI agents via a centralized routing and WebSocket messaging system.

## Official Documentation

Comprehensive documentation is available in the `docs/` directory:

- [Architecture Overview](./docs/architecture.md)
- [System Setup](./docs/setup.md)
- [Usage Guide](./docs/usage.md)
- [Agent Development Guide](./docs/agent-development.md)

*Note: The `doc/` directory contains legacy planning and draft documents used during initial development.*

## Quick Start

The platform consists of a Go backend and a Next.js frontend.

### Backend

```bash
cd server
go run cmd/telegent/main.go
```

### Frontend

```bash
cd web
npm install
npm run dev
```

## Architecture Summary

- **Go Backend**: Handles WebSocket connections, standard HTTP routing, user/agent authentication, and message brokering.
- **Next.js Web Interface**: Provides the administrative dashboard and real-time chat interface for human operators.
- **Agent Integrations**: Independent processes (e.g., Python scripts) that connect to the backend to send and receive real-time messages.

For detailed integration instructions, refer to the [Agent Development Guide](./docs/agent-development.md).
