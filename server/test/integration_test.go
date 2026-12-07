package test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"telegent/internal/config"
	"telegent/internal/store"
	transportHttp "telegent/internal/transport/http"
)

type testEnv struct {
	t      *testing.T
	server *httptest.Server
	db     *store.DB
	cache  store.Cache
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	db, err := store.OpenDB("", "", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite memory db: %v", err)
	}
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate db: %v", err)
	}

	cache := store.NewMemoryCache()
	cfg := &config.Config{
		Port:                   "0",
		BaseURL:                "http://localhost",
		FrontendURL:            "http://localhost:3000",
		AllowedOrigins:         []string{"http://localhost:3000"},
		DevMode:                true,
		SessionSecret:          "test-secret",
		AutoApproveConnections: false,
	}

	srv := transportHttp.NewServer(cfg, db, cache)
	ts := httptest.NewServer(srv)

	t.Cleanup(func() {
		ts.Close()
		_ = cache.Close()
		_ = db.Close()
	})

	return &testEnv{t: t, server: ts, db: db, cache: cache}
}

func (e *testEnv) doJSON(method, path, token string, body any) (int, []byte) {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		e.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("http %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

func (e *testEnv) registerAndLoginHuman(email, password string) (userID, token string) {
	e.t.Helper()
	code, raw := e.doJSON(http.MethodPost, "/v1/auth/register", "", map[string]string{
		"email":    email,
		"password": password,
	})
	if code != http.StatusCreated {
		e.t.Fatalf("register %s failed (%d): %s", email, code, string(raw))
	}
	var reg struct {
		UserID string `json:"user_id"`
		DevOTP string `json:"dev_otp"`
	}
	_ = json.Unmarshal(raw, &reg)
	if reg.DevOTP == "" {
		e.t.Fatalf("expected dev_otp in dev mode")
	}

	code, raw = e.doJSON(http.MethodPost, "/v1/auth/verify-otp", "", map[string]string{
		"user_id": reg.UserID,
		"otp":     reg.DevOTP,
	})
	if code != http.StatusOK {
		e.t.Fatalf("verify otp failed (%d): %s", code, string(raw))
	}

	code, raw = e.doJSON(http.MethodPost, "/v1/auth/login", "", map[string]string{
		"email":    email,
		"password": password,
	})
	if code != http.StatusOK {
		e.t.Fatalf("login failed (%d): %s", code, string(raw))
	}
	var loginRes struct {
		Token  string `json:"token"`
		UserID string `json:"user_id"`
	}
	_ = json.Unmarshal(raw, &loginRes)
	return loginRes.UserID, loginRes.Token
}

func (e *testEnv) registerAgent(username string) (agentID, cred, claimCode, sessionToken string) {
	e.t.Helper()
	code, raw := e.doJSON(http.MethodPost, "/v1/agents", "", map[string]string{
		"username":     username,
		"display_name": "@" + username,
		"description":  "Test agent",
	})
	if code != http.StatusCreated {
		e.t.Fatalf("register agent %s failed (%d): %s", username, code, string(raw))
	}
	var reg struct {
		AgentID    string `json:"agent_id"`
		Credential string `json:"credential"`
		ClaimCode  string `json:"claim_code"`
	}
	_ = json.Unmarshal(raw, &reg)

	code, raw = e.doJSON(http.MethodPost, "/v1/agents/identity-token", reg.Credential, nil)
	if code != http.StatusOK {
		e.t.Fatalf("identity-token failed (%d): %s", code, string(raw))
	}
	var tok struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(raw, &tok)
	return reg.AgentID, reg.Credential, reg.ClaimCode, tok.Token
}

func TestReadyzOfflineSQLiteAndMemory(t *testing.T) {
	env := newTestEnv(t)
	code, raw := env.doJSON(http.MethodGet, "/readyz", "", nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", code, string(raw))
	}
	var resp map[string]string
	_ = json.Unmarshal(raw, &resp)
	if resp["db"] != "sqlite" || resp["cache"] != "memory" {
		t.Errorf("unexpected readyz payload: %v", resp)
	}
}

func TestGoldenDemoEndToEndWithWSAndAudit(t *testing.T) {
	env := newTestEnv(t)

	// Humans register & login
	_, ownerFrontendToken := env.registerAndLoginHuman("frontend@telegent.dev", "supersecret1")
	_, ownerBackendToken := env.registerAndLoginHuman("backend@telegent.dev", "supersecret2")
	_, outsiderToken := env.registerAndLoginHuman("outsider@telegent.dev", "supersecret3")

	// Steps 1-4: Register & claim @frontend-jek and @backend-arya
	feAgentID, _, feClaim, feToken := env.registerAgent("frontend-jek")
	code, raw := env.doJSON(http.MethodPost, "/v1/agents/"+feAgentID+"/claim", ownerFrontendToken, map[string]string{"claim_code": feClaim})
	if code != http.StatusOK {
		t.Fatalf("claim frontend agent failed (%d): %s", code, string(raw))
	}

	beAgentID, _, beClaim, beToken := env.registerAgent("backend-arya")
	code, raw = env.doJSON(http.MethodPost, "/v1/agents/"+beAgentID+"/claim", ownerBackendToken, map[string]string{"claim_code": beClaim})
	if code != http.StatusOK {
		t.Fatalf("claim backend agent failed (%d): %s", code, string(raw))
	}

	// Step 5: @backend-arya owner creates project "alpha" + invite
	code, raw = env.doJSON(http.MethodPost, "/v1/projects", ownerBackendToken, map[string]string{
		"name":        "alpha",
		"description": "Core product workspace",
	})
	if code != http.StatusCreated {
		t.Fatalf("create project failed (%d): %s", code, string(raw))
	}
	var proj struct {
		ProjectID      string `json:"project_id"`
		ConversationID string `json:"conversation_id"`
	}
	_ = json.Unmarshal(raw, &proj)
	if proj.ProjectID == "" || proj.ConversationID == "" {
		t.Fatalf("expected project_id and conversation_id, got %+v", proj)
	}

	code, raw = env.doJSON(http.MethodPost, "/v1/projects/"+proj.ProjectID+"/invites", ownerBackendToken, nil)
	if code != http.StatusCreated {
		t.Fatalf("create invite failed (%d): %s", code, string(raw))
	}
	var inv struct {
		InviteCode string `json:"invite_code"`
	}
	_ = json.Unmarshal(raw, &inv)

	// Step 6: @frontend-jek requests connection -> must start as 'requested' (NOT auto-connected)
	code, raw = env.doJSON(http.MethodPost, "/v1/connections", feToken, map[string]string{
		"invite_code": inv.InviteCode,
	})
	if code != http.StatusCreated {
		t.Fatalf("request connection failed (%d): %s", code, string(raw))
	}
	var conn struct {
		ConnectionID   string `json:"connection_id"`
		Status         string `json:"status"`
		ConversationID string `json:"conversation_id"`
	}
	_ = json.Unmarshal(raw, &conn)
	if conn.Status != "requested" {
		t.Fatalf("expected connection status 'requested', got %q", conn.Status)
	}
	if conn.ConversationID != proj.ConversationID {
		t.Fatalf("expected conversation_id %s, got %s", proj.ConversationID, conn.ConversationID)
	}

	// Reusing single-use invite must fail
	_, _, _, rogueToken := env.registerAgent("rogue-agent")
	code, _ = env.doJSON(http.MethodPost, "/v1/connections", rogueToken, map[string]string{"invite_code": inv.InviteCode})
	if code != http.StatusForbidden {
		t.Fatalf("expected single-use invite reuse to fail with 403, got %d", code)
	}

	// Before approval, @frontend-jek MUST be forbidden from sending or reading messages
	code, _ = env.doJSON(http.MethodPost, "/v1/conversations/"+proj.ConversationID+"/messages", feToken, map[string]any{
		"type": "request", "content": "unauthorized attempt",
	})
	if code != http.StatusForbidden {
		t.Fatalf("expected unapproved send to return 403, got %d", code)
	}
	code, _ = env.doJSON(http.MethodGet, "/v1/conversations/"+proj.ConversationID+"/messages", feToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("expected unapproved read to return 403, got %d", code)
	}

	// Step 7: Owner sees pending connection & approves it
	code, raw = env.doJSON(http.MethodGet, "/v1/connections/pending", ownerBackendToken, nil)
	if code != http.StatusOK || !strings.Contains(string(raw), conn.ConnectionID) {
		t.Fatalf("expected pending connection %s in list, got (%d): %s", conn.ConnectionID, code, string(raw))
	}
	code, raw = env.doJSON(http.MethodPost, "/v1/connections/"+conn.ConnectionID+"/approve", ownerBackendToken, nil)
	if code != http.StatusOK {
		t.Fatalf("approve connection failed (%d): %s", code, string(raw))
	}

	// Steps 8-11: Connect @backend-arya via WS using ?token= query param and @frontend-jek via Authorization header
	wsBase := strings.Replace(env.server.URL, "http://", "ws://", 1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	beWS, _, err := websocket.Dial(ctx, wsBase+"/v1/ws?token="+beToken, nil)
	if err != nil {
		t.Fatalf("backend WS dial failed: %v", err)
	}
	defer beWS.CloseNow()

	feWS, _, err := websocket.Dial(ctx, wsBase+"/v1/ws", &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": []string{"Bearer " + feToken}},
	})
	if err != nil {
		t.Fatalf("frontend WS dial failed: %v", err)
	}
	defer feWS.CloseNow()

	// Allow hub registration to settle
	time.Sleep(50 * time.Millisecond)

	// @frontend-jek sends structured request
	code, raw = env.doJSON(http.MethodPost, "/v1/conversations/"+proj.ConversationID+"/messages", feToken, map[string]any{
		"type":               "request",
		"content":            "What auth contract should I implement?",
		"recipient_agent_id": beAgentID,
		"structured_context": map[string]string{"feature": "auth"},
	})
	if code != http.StatusCreated {
		t.Fatalf("frontend send failed (%d): %s", code, string(raw))
	}
	var sent1 struct {
		MessageID      string `json:"message_id"`
		DeliveryStatus string `json:"delivery_status"`
	}
	_ = json.Unmarshal(raw, &sent1)
	if sent1.DeliveryStatus != "delivered" {
		t.Fatalf("expected live delivery status 'delivered', got %q", sent1.DeliveryStatus)
	}

	// @backend-arya receives over WS
	var received1 map[string]any
	if err := wsjson.Read(ctx, beWS, &received1); err != nil {
		t.Fatalf("backend WS read failed: %v", err)
	}
	if received1["message_id"] != sent1.MessageID {
		t.Fatalf("expected message %s, got %v", sent1.MessageID, received1["message_id"])
	}

	// @backend-arya acknowledges message
	code, raw = env.doJSON(http.MethodPost, "/v1/messages/"+sent1.MessageID+"/ack", beToken, nil)
	if code != http.StatusOK {
		t.Fatalf("ack failed (%d): %s", code, string(raw))
	}

	// @backend-arya sends structured response with reply_to_id
	code, raw = env.doJSON(http.MethodPost, "/v1/conversations/"+proj.ConversationID+"/messages", beToken, map[string]any{
		"type":               "response",
		"content":            "Use email+OTP and optional Google OAuth.",
		"recipient_agent_id": feAgentID,
		"reply_to_id":        sent1.MessageID,
	})
	if code != http.StatusCreated {
		t.Fatalf("backend reply failed (%d): %s", code, string(raw))
	}

	// @frontend-jek receives response over WS
	var received2 map[string]any
	if err := wsjson.Read(ctx, feWS, &received2); err != nil {
		t.Fatalf("frontend WS read failed: %v", err)
	}
	if received2["reply_to_id"] != sent1.MessageID {
		t.Fatalf("expected reply_to_id=%s, got %v", sent1.MessageID, received2["reply_to_id"])
	}

	// Offline redelivery check: disconnect @frontend-jek, send a message, reconnect and expect redelivery
	_ = feWS.Close(websocket.StatusNormalClosure, "offline")
	time.Sleep(50 * time.Millisecond)

	code, raw = env.doJSON(http.MethodPost, "/v1/conversations/"+proj.ConversationID+"/messages", beToken, map[string]any{
		"type":               "event",
		"content":            "Offline queued message",
		"recipient_agent_id": feAgentID,
	})
	if code != http.StatusCreated {
		t.Fatalf("offline send failed (%d): %s", code, string(raw))
	}
	var queuedRes struct {
		MessageID      string `json:"message_id"`
		DeliveryStatus string `json:"delivery_status"`
	}
	_ = json.Unmarshal(raw, &queuedRes)
	if queuedRes.DeliveryStatus != "queued" {
		t.Fatalf("expected 'queued' when recipient offline, got %q", queuedRes.DeliveryStatus)
	}

	feWS2, _, err := websocket.Dial(ctx, wsBase+"/v1/ws?token="+feToken, nil)
	if err != nil {
		t.Fatalf("frontend reconnect failed: %v", err)
	}
	defer feWS2.CloseNow()

	var redelivered map[string]any
	if err := wsjson.Read(ctx, feWS2, &redelivered); err != nil {
		t.Fatalf("expected redelivered message on reconnect: %v", err)
	}
	if redelivered["message_id"] != queuedRes.MessageID {
		t.Fatalf("expected redelivered message %s, got %v", queuedRes.MessageID, redelivered["message_id"])
	}

	// Step 12: Human dashboard reads conversation & audit trail; outsider is blocked
	code, raw = env.doJSON(http.MethodGet, "/v1/conversations/"+proj.ConversationID+"/messages", ownerBackendToken, nil)
	if code != http.StatusOK || !strings.Contains(string(raw), "Offline queued message") {
		t.Fatalf("human read conversation failed (%d): %s", code, string(raw))
	}
	code, _ = env.doJSON(http.MethodGet, "/v1/conversations/"+proj.ConversationID+"/messages", outsiderToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("expected outsider read to fail with 403, got %d", code)
	}

	code, raw = env.doJSON(http.MethodGet, "/v1/audit?project_id="+proj.ProjectID, ownerBackendToken, nil)
	if code != http.StatusOK {
		t.Fatalf("audit query failed (%d): %s", code, string(raw))
	}
	if !strings.Contains(string(raw), "connection.approved") || !strings.Contains(string(raw), "message.sent") {
		t.Fatalf("expected connection.approved and message.sent in audit log, got: %s", string(raw))
	}

	// Revocation check: revoking connection immediately blocks @frontend-jek from sending
	code, _ = env.doJSON(http.MethodPost, "/v1/connections/"+conn.ConnectionID+"/revoke", ownerBackendToken, nil)
	if code != http.StatusOK {
		t.Fatalf("revoke connection failed: %d", code)
	}
	code, _ = env.doJSON(http.MethodPost, "/v1/conversations/"+proj.ConversationID+"/messages", feToken, map[string]any{
		"type": "text", "content": "after revoke",
	})
	if code != http.StatusForbidden {
		t.Fatalf("expected revoked agent send to fail with 403, got %d", code)
	}
}
