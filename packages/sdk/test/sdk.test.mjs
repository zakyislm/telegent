import test from "node:test";
import assert from "node:assert/strict";
import { TelegentClient, TelegentError } from "../src/index.mjs";

test("TelegentClient computes wsUrl from http and https apiUrl", () => {
  const httpClient = new TelegentClient({ apiUrl: "http://localhost:8080/" });
  assert.equal(httpClient.apiUrl, "http://localhost:8080");
  assert.equal(httpClient.wsUrl, "ws://localhost:8080/v1/ws");

  const httpsClient = new TelegentClient({ apiUrl: "https://api.telegent.dev" });
  assert.equal(httpsClient.wsUrl, "wss://api.telegent.dev/v1/ws");
});

test("TelegentClient rejects authenticate without credential", async () => {
  const client = new TelegentClient({ apiUrl: "http://localhost:8080" });
  await assert.rejects(
    () => client.authenticate(),
    (err) => err instanceof TelegentError && err.code === "missing_credential"
  );
});
