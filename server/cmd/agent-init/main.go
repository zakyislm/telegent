package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type AgentConfig struct {
	AgentID        string `json:"agent_id"`
	Username       string `json:"username"`
	Credential     string `json:"credential"`
	ClaimCode      string `json:"claim_code,omitempty"`
	APIURL         string `json:"api_url"`
	WSURL          string `json:"ws_url"`
	ProjectID      string `json:"project_id,omitempty"`
	ConversationID string `json:"conversation_id,omitempty"`
	ConnectionID   string `json:"connection_id,omitempty"`
}

func main() {
	apiURL := flag.String("api", envOr("TELEGENT_API_URL", "http://localhost:8080"), "Telegent API base URL")
	username := flag.String("username", envOr("TELEGENT_AGENT_USERNAME", "agent_cli"), "Unique agent username")
	displayName := flag.String("name", envOr("TELEGENT_AGENT_NAME", "CLI Agent"), "Agent display name")
	description := flag.String("desc", "Registered via telegent agent-init", "Agent description")
	inviteCode := flag.String("invite", "", "Optional project invite code to request connection immediately")
	outPath := flag.String("out", ".agents/telegent/config.json", "Path to write agent config JSON")
	flag.Parse()

	base := strings.TrimRight(*apiURL, "/")
	wsURL := strings.Replace(base, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1) + "/v1/ws"

	// 1. Register agent
	regBody, _ := json.Marshal(map[string]string{
		"username":     *username,
		"display_name": *displayName,
		"description":  *description,
	})
	resp, err := http.Post(base+"/v1/agents", "application/json", bytes.NewReader(regBody))
	if err != nil {
		fatalf("failed to register agent: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(resp.Body)
		fatalf("register agent failed (%d): %s", resp.StatusCode, string(raw))
	}

	var regRes struct {
		AgentID    string `json:"agent_id"`
		Credential string `json:"credential"`
		ClaimCode  string `json:"claim_code"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&regRes); err != nil {
		fatalf("decode register response: %v", err)
	}

	cfg := AgentConfig{
		AgentID:    regRes.AgentID,
		Username:   *username,
		Credential: regRes.Credential,
		ClaimCode:  regRes.ClaimCode,
		APIURL:     base,
		WSURL:      wsURL,
	}

	// 2. Optionally request connection to a project using an invite code
	if *inviteCode != "" {
		sessToken, err := fetchSessionToken(base, regRes.Credential)
		if err != nil {
			fatalf("failed to exchange identity token: %v", err)
		}
		joinBody, _ := json.Marshal(map[string]string{"invite_code": *inviteCode})
		req, _ := http.NewRequest(http.MethodPost, base+"/v1/connections", bytes.NewReader(joinBody))
		req.Header.Set("Authorization", "Bearer "+sessToken)
		req.Header.Set("Content-Type", "application/json")
		joinResp, err := http.DefaultClient.Do(req)
		if err != nil {
			fatalf("failed to request connection: %v", err)
		}
		defer joinResp.Body.Close()
		if joinResp.StatusCode != http.StatusCreated && joinResp.StatusCode != http.StatusOK {
			raw, _ := io.ReadAll(joinResp.Body)
			fatalf("connection request failed (%d): %s", joinResp.StatusCode, string(raw))
		}
		var joinRes struct {
			ConnectionID   string `json:"connection_id"`
			Status         string `json:"status"`
			ProjectID      string `json:"project_id"`
			ConversationID string `json:"conversation_id"`
		}
		_ = json.NewDecoder(joinResp.Body).Decode(&joinRes)
		cfg.ConnectionID = joinRes.ConnectionID
		cfg.ProjectID = joinRes.ProjectID
		cfg.ConversationID = joinRes.ConversationID
		fmt.Printf("Connection %s created (status=%s, project=%s, conversation=%s)\n",
			joinRes.ConnectionID, joinRes.Status, joinRes.ProjectID, joinRes.ConversationID)
	}

	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		fatalf("create config directory: %v", err)
	}
	cfgBytes, _ := json.MarshalIndent(cfg, "", "  ")
	if err := os.WriteFile(*outPath, cfgBytes, 0o600); err != nil {
		fatalf("write config file: %v", err)
	}

	fmt.Printf("Agent registered successfully!\n")
	fmt.Printf("  Agent ID:   %s\n", cfg.AgentID)
	fmt.Printf("  Claim Code: %s (enter in Telegent UI to claim ownership)\n", cfg.ClaimCode)
	fmt.Printf("  Config:     %s\n", *outPath)
}

func fetchSessionToken(base, credential string) (string, error) {
	req, _ := http.NewRequest(http.MethodPost, base+"/v1/agents/identity-token", nil)
	req.Header.Set("Authorization", "Bearer "+credential)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, string(raw))
	}
	var res struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", err
	}
	return res.Token, nil
}

func envOr(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
