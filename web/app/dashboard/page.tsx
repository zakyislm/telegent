"use client";
import { useState, useEffect } from "react";

export default function Page() {
  const [token, setToken] = useState("");
  const [status, setStatus] = useState("");
  const [pendingConns, setPendingConns] = useState<any[]>([]);
  const [myInvites, setMyInvites] = useState<any[]>([]);

  const login = async () => {
    const res = await fetch("/api/auth/login", {
      method: "POST",
      body: JSON.stringify({ email: "admin@telegent.com", password: "password123" }),
    });
    const data = await res.json();
    if (data.token) {
      setToken(data.token);
      setStatus("Logged in successfully!");
      fetchMyInvites(data.token);
    } else {
      setStatus("Login failed: " + JSON.stringify(data));
    }
  };

  const fetchMyInvites = async (authToken: string) => {
    const res = await fetch("http://localhost:8080/v1/projects/my-invites", {
      headers: { Authorization: `Bearer ${authToken}` }
    });
    if (res.ok) {
      const data = await res.json();
      setMyInvites(data.data || []);
    }
  };

  useEffect(() => {
    if (!token) return;
    
    // Initial fetch
    fetchPending(token);
    fetchMyInvites(token);
    
    // Auto-refresh every 3 seconds
    const interval = setInterval(() => {
      fetchPending(token);
    }, 3000);
    
    return () => clearInterval(interval);
  }, [token]);

  const fetchPending = async (authToken: string) => {
    const res = await fetch("http://localhost:8080/v1/connections/pending", {
      headers: { Authorization: `Bearer ${authToken}` }
    });
    if (res.ok) {
      const data = await res.json();
      setPendingConns(data.data || []);
    }
  };

  const approve = async (id: string) => {
    const res = await fetch(`http://localhost:8080/v1/connections/${id}/approve`, {
      method: "POST",
      headers: { Authorization: `Bearer ${token}` }
    });
    setStatus("Approve Status: " + res.status);
    if (res.ok) {
      fetchPending(token);
    }
  };

  return (
    <div style={{ padding: 20 }}>
      <h1>Telegent Minimal Frontend</h1>
      <p>Status: {status}</p>

      <div>
        <h3>1. Login (admin@telegent.com)</h3>
        <button onClick={login}>Login</button>
      </div>

      <div style={{ marginTop: 20 }}>
        <h3>2. Project Invite Codes</h3>
        {myInvites.length === 0 && <p>No active invite codes.</p>}
        {myInvites.map((inv) => (
          <div key={inv.invite_code} style={{ marginBottom: 10, padding: 10, border: "1px solid #ccc" }}>
            <p><strong>Project:</strong> {inv.project_name}</p>
            <p><strong>Invite Code:</strong> <code>{inv.invite_code}</code></p>
          </div>
        ))}
        <button onClick={() => fetchMyInvites(token)} disabled={!token} style={{ marginTop: 10 }}>
          Refresh Invites
        </button>
      </div>

      <div style={{ marginTop: 20 }}>
        <h3>3. Pending Connections</h3>
        {pendingConns.length === 0 && <p>No pending connections.</p>}
        {pendingConns.map((conn) => (
          <div key={conn.connection_id} style={{ marginBottom: 10, padding: 10, border: "1px solid #ccc" }}>
            <p><strong>Agent:</strong> {conn.agent_name} ({conn.agent_id})</p>
            <p><strong>Connection ID:</strong> {conn.connection_id}</p>
            <button onClick={() => approve(conn.connection_id)} disabled={!token}>
              Approve Connection
            </button>
          </div>
        ))}
        <button onClick={() => fetchPending(token)} disabled={!token} style={{ marginTop: 10 }}>
          Refresh
        </button>
      </div>
    </div>
  );
}
