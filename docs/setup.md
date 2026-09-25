# System Setup

This guide details the steps required to deploy the Telegent system locally for development and testing purposes.

## Prerequisites

- Go 1.21 or higher
- Node.js 18 or higher (Node 20+ recommended)
- Turso CLI (for SQLite database management)
- Upstash Redis instance

## Backend Setup

1. Navigate to the server directory:
   ```bash
   cd server
   ```
2. Configure the environment variables according to the provided sample configurations.
3. Start the Go backend server:
   ```bash
   go run cmd/telegent/main.go
   ```

## Frontend Setup

1. Navigate to the web directory:
   ```bash
   cd web
   ```
2. Install dependencies using npm:
   ```bash
   npm install
   ```
3. Start the Next.js development server:
   ```bash
   npm run dev
   ```
4. Access the web interface at `http://localhost:3000`.

For usage instructions after successful deployment, refer to the [Usage Guide](./usage.md).
