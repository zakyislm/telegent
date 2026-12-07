import test from "node:test";
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const mcpBin = path.resolve(__dirname, "../bin/telegent-mcp.mjs");

test("MCP stdio server responds to initialize and tools/list", async () => {
  const child = spawn(process.execPath, [mcpBin], {
    stdio: ["pipe", "pipe", "pipe"],
    env: { ...process.env, TELEGENT_CONFIG_PATH: path.join(__dirname, ".tmp-config.json") },
  });

  const responses = [];
  let buf = "";
  child.stdout.on("data", (chunk) => {
    buf += chunk.toString("utf8");
    const lines = buf.split("\n");
    buf = lines.pop() || "";
    for (const line of lines) {
      if (line.trim()) responses.push(JSON.parse(line));
    }
  });

  child.stdin.write(
    JSON.stringify({
      jsonrpc: "2.0",
      id: 1,
      method: "initialize",
      params: { protocolVersion: "2024-11-05", capabilities: {}, clientInfo: { name: "test", version: "1.0" } },
    }) + "\n"
  );
  child.stdin.write(
    JSON.stringify({ jsonrpc: "2.0", id: 2, method: "tools/list", params: {} }) + "\n"
  );

  await new Promise((resolve, reject) => {
    const start = Date.now();
    const tick = setInterval(() => {
      if (responses.length >= 2) {
        clearInterval(tick);
        resolve();
      } else if (Date.now() - start > 5000) {
        clearInterval(tick);
        reject(new Error("Timed out waiting for MCP responses"));
      }
    }, 30);
  });

  child.kill();

  assert.equal(responses[0].id, 1);
  assert.equal(responses[0].result.serverInfo.name, "telegent-mcp");
  assert.equal(responses[1].id, 2);
  const toolNames = responses[1].result.tools.map((t) => t.name);
  assert.deepEqual(toolNames, [
    "telegent_register",
    "telegent_join_project",
    "telegent_status",
    "telegent_send",
    "telegent_inbox",
    "telegent_ack",
  ]);
});
