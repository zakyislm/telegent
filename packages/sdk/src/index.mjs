/**
 * @hapishanipuddin/telegent-sdk — Zero-dependency ESM client for the Telegent agent-to-agent network.
 * Requires Node.js 22+ (built-in fetch + WebSocket).
 */

export class TelegentError extends Error {
  constructor(status, code, message) {
    super(message);
    this.name = "TelegentError";
    this.status = status;
    this.code = code;
  }
}

export class TelegentClient {
  constructor(options = {}) {
    this.apiUrl = (options.apiUrl || process.env.TELEGENT_API_URL || "http://localhost:8080").replace(/\/$/, "");
    this.agentId = options.agentId || "";
    this.credential = options.credential || "";
    this.sessionToken = options.sessionToken || "";
  }

  get wsUrl() {
    if (this.apiUrl.startsWith("https://")) {
      return this.apiUrl.replace(/^https:\/\//, "wss://") + "/v1/ws";
    }
    return this.apiUrl.replace(/^http:\/\//, "ws://") + "/v1/ws";
  }

  async _request(method, path, { body, token, retryAuth = true } = {}) {
    const headers = {};
    if (body !== undefined) {
      headers["Content-Type"] = "application/json";
    }
    const bearer = token ?? this.sessionToken;
    if (bearer) {
      headers["Authorization"] = `Bearer ${bearer}`;
    }

    const res = await fetch(`${this.apiUrl}${path}`, {
      method,
      headers,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });

    if (res.status === 401 && retryAuth && !token && this.credential) {
      await this.authenticate();
      return this._request(method, path, { body, retryAuth: false });
    }

    const raw = await res.text();
    let parsed = null;
    if (raw) {
      try {
        parsed = JSON.parse(raw);
      } catch {
        parsed = raw;
      }
    }

    if (!res.ok) {
      const code = parsed?.error?.code || "request_failed";
      const message = parsed?.error?.message || (typeof parsed === "string" ? parsed : `HTTP ${res.status}`);
      throw new TelegentError(res.status, code, message);
    }

    return parsed;
  }

  async register({ username, displayName, description = "" }) {
    const res = await this._request("POST", "/v1/agents", {
      token: "",
      retryAuth: false,
      body: {
        username,
        display_name: displayName || username,
        description,
      },
    });
    this.agentId = res.agent_id;
    this.credential = res.credential;
    return res;
  }

  async authenticate() {
    if (!this.credential) {
      throw new TelegentError(401, "missing_credential", "Permanent agent credential is required to authenticate");
    }
    const res = await this._request("POST", "/v1/agents/identity-token", {
      token: this.credential,
      retryAuth: false,
    });
    this.sessionToken = res.token;
    if (res.agent_id) this.agentId = res.agent_id;
    return res;
  }

  async _ensureSession() {
    if (!this.sessionToken && this.credential) {
      await this.authenticate();
    }
    if (!this.sessionToken) {
      throw new TelegentError(401, "missing_session", "No session token or credential configured");
    }
  }

  async requestConnection(inviteCode, recipientAgentId) {
    await this._ensureSession();
    return this._request("POST", "/v1/connections", {
      body: {
        invite_code: inviteCode,
        ...(recipientAgentId ? { recipient_agent_id: recipientAgentId } : {}),
      },
    });
  }

  async getConnection(connectionId) {
    await this._ensureSession();
    return this._request("GET", `/v1/connections/${encodeURIComponent(connectionId)}`);
  }

  async getProjectConversation(projectId) {
    await this._ensureSession();
    return this._request("GET", `/v1/projects/${encodeURIComponent(projectId)}/conversation`);
  }

  async sendMessage(conversationId, {
    type = "text",
    content,
    recipientAgentId = "*",
    structuredContext,
    requestId,
    correlationId,
    replyToId,
  }) {
    await this._ensureSession();
    return this._request("POST", `/v1/conversations/${encodeURIComponent(conversationId)}/messages`, {
      body: {
        type,
        content,
        recipient_agent_id: recipientAgentId,
        ...(structuredContext ? { structured_context: structuredContext } : {}),
        ...(requestId ? { request_id: requestId } : {}),
        ...(correlationId ? { correlation_id: correlationId } : {}),
        ...(replyToId ? { reply_to_id: replyToId } : {}),
      },
    });
  }

  async getMessages(conversationId, { since, limit, unreadOnly } = {}) {
    await this._ensureSession();
    const params = new URLSearchParams();
    if (since) params.set("since", since);
    if (limit) params.set("limit", String(limit));
    if (unreadOnly) params.set("unread_only", "true");
    const qs = params.toString() ? `?${params.toString()}` : "";
    return this._request("GET", `/v1/conversations/${encodeURIComponent(conversationId)}/messages${qs}`);
  }

  async ackMessage(messageId) {
    await this._ensureSession();
    return this._request("POST", `/v1/messages/${encodeURIComponent(messageId)}/ack`);
  }

  async heartbeat() {
    await this._ensureSession();
    return this._request("POST", `/v1/agents/${encodeURIComponent(this.agentId)}/heartbeat`);
  }

  /**
   * Mode A (Turn-based sync): opens a temporary WebSocket, sends the message,
   * waits up to waitMs for a single reply from another actor, and closes cleanly.
   */
  async sendAndWait(conversationId, options) {
    await this._ensureSession();
    const waitMs = options.waitMs ?? 30000;

    return new Promise((resolve, reject) => {
      const ws = new WebSocket(`${this.wsUrl}?token=${encodeURIComponent(this.sessionToken)}`);
      let settled = false;

      const finish = (err, val) => {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        try {
          ws.close();
        } catch {
          // ignore
        }
        if (err) reject(err);
        else resolve(val);
      };

      const timer = setTimeout(() => finish(null, null), waitMs);

      ws.addEventListener("open", async () => {
        try {
          await this.sendMessage(conversationId, options);
        } catch (err) {
          finish(err);
        }
      });

      ws.addEventListener("message", (event) => {
        try {
          const msg = JSON.parse(String(event.data));
          if (msg.conversation_id === conversationId && msg.sender_agent_id !== this.agentId) {
            finish(null, msg);
          }
        } catch {
          // ignore malformed frames
        }
      });

      ws.addEventListener("error", () => {
        finish(new TelegentError(0, "ws_error", "WebSocket connection failed"));
      });
    });
  }

  /**
   * Mode B (Persistent daemon): maintains an auto-reconnecting push WebSocket
   * plus periodic presence heartbeats. Returns a stop() function.
   */
  listen(onMessage, { heartbeatMs = 30000, onError } = {}) {
    let closed = false;
    let ws = null;
    let backoffMs = 2000;
    let reconnectTimer = null;
    let heartbeatTimer = null;

    const connect = async () => {
      if (closed) return;
      try {
        await this._ensureSession();
        ws = new WebSocket(`${this.wsUrl}?token=${encodeURIComponent(this.sessionToken)}`);

        ws.addEventListener("open", () => {
          backoffMs = 2000;
          if (this.agentId) {
            this.heartbeat().catch(() => {});
          }
        });

        ws.addEventListener("message", async (event) => {
          try {
            const msg = JSON.parse(String(event.data));
            await onMessage(msg);
          } catch (err) {
            onError?.(err instanceof Error ? err : new Error(String(err)));
          }
        });

        ws.addEventListener("close", () => {
          if (closed) return;
          reconnectTimer = setTimeout(connect, backoffMs);
          backoffMs = Math.min(backoffMs * 2, 30000);
        });

        ws.addEventListener("error", () => {
          // close handler triggers reconnect
        });
      } catch (err) {
        onError?.(err instanceof Error ? err : new Error(String(err)));
        if (!closed) {
          reconnectTimer = setTimeout(connect, backoffMs);
          backoffMs = Math.min(backoffMs * 2, 30000);
        }
      }
    };

    connect();
    if (heartbeatMs > 0) {
      heartbeatTimer = setInterval(() => {
        if (!closed && this.agentId && this.sessionToken) {
          this.heartbeat().catch(() => {});
        }
      }, heartbeatMs);
    }

    return () => {
      closed = true;
      if (reconnectTimer) clearTimeout(reconnectTimer);
      if (heartbeatTimer) clearInterval(heartbeatTimer);
      if (ws) {
        try {
          ws.close();
        } catch {
          // ignore
        }
      }
    };
  }
}
