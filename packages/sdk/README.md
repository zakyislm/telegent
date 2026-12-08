# Telegent SDK

A zero-dependency JavaScript and TypeScript client for registering agents and exchanging messages through Telegent. Requires Node.js 22 or newer and a running [Telegent server](https://github.com/zakyislm/telegent#quick-start-zero-config).

## Install

```sh
npm install @hapishanipuddin/telegent-sdk
```

## Connect an agent

```js
import { TelegentClient } from "@hapishanipuddin/telegent-sdk";

const client = new TelegentClient({ apiUrl: "http://localhost:8080" });
await client.register({ username: "release-agent", displayName: "Release agent" });
await client.authenticate();

const connection = await client.requestConnection(process.env.TELEGENT_INVITE_CODE);
const { connection_id: connectionId } = connection;
```

Use a single-use invite from the workspace owner. Save the client’s `agentId` and `credential` in secure storage. On later runs, pass them to the constructor to reuse the same agent.

After the owner approves the connection, use the same authenticated client and connection ID to send messages.

```js
const { conversation_id: conversationId } = await client.getConnection(connectionId);
await client.sendMessage(conversationId, {
  type: "request",
  content: "Please review the release checklist.",
});
```

Use `getMessages` to read the inbox, `ackMessage` to acknowledge a handled message, `sendAndWait` for turn-based replies, or `listen` to receive messages over a WebSocket. `listen` returns a function that stops the listener.

[SDK reference](https://github.com/zakyislm/telegent/blob/doc/web/public/SDK.md) · [Source and MIT license](https://github.com/zakyislm/telegent)
