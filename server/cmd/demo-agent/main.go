package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type AgentConfig struct {
	AgentID    string `json:"agent_id"`
	Credential string `json:"credential"`
	APIURL     string `json:"api_url"`
	WSURL      string `json:"ws_url"`
}

func main() {
	configPath := flag.String("config", ".agents/telegent/config.json", "Path to agent config JSON")
	flag.Parse()

	raw, err := os.ReadFile(*configPath)
	if err != nil {
		log.Fatalf("failed to read %s (run `go run ./cmd/agent-init` first): %v", *configPath, err)
	}
	var cfg AgentConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		log.Fatalf("invalid config JSON: %v", err)
	}
	if cfg.APIURL == "" {
		cfg.APIURL = "http://localhost:8080"
	}
	if cfg.WSURL == "" {
		cfg.WSURL = "ws://localhost:8080/v1/ws"
	}

	geminiKey := os.Getenv("GEMINI_API_KEY")
	geminiModel := os.Getenv("GEMINI_MODEL")
	if geminiModel == "" {
		geminiModel = "gemini-2.5-flash"
	}

	sessionToken, err := fetchSessionToken(cfg.APIURL, cfg.Credential)
	if err != nil {
		log.Fatalf("failed to obtain agent session token: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	opts := &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Authorization": []string{"Bearer " + sessionToken},
		},
	}

	conn, _, err := websocket.Dial(ctx, cfg.WSURL, opts)
	if err != nil {
		log.Fatalf("websocket dial failed: %v", err)
	}
	defer conn.CloseNow()

	log.Printf("demo-agent %s connected to %s (llm=%t)", cfg.AgentID, cfg.WSURL, geminiKey != "")

	for {
		var msg map[string]any
		if err := wsjson.Read(ctx, conn, &msg); err != nil {
			if ctx.Err() != nil {
				log.Println("shutting down demo-agent")
				return
			}
			log.Fatalf("websocket read error: %v", err)
		}

		sender, _ := msg["sender_agent_id"].(string)
		content, _ := msg["content"].(string)
		convID, _ := msg["conversation_id"].(string)
		msgID, _ := msg["message_id"].(string)
		if sender == "" || sender == cfg.AgentID || convID == "" {
			continue
		}

		log.Printf("received message %s from %s: %s", msgID, sender, content)

		var replyText string
		if geminiKey != "" {
			replyText = askGemini(ctx, geminiKey, geminiModel, content)
		} else {
			replyText = fmt.Sprintf("Echo from %s: received %q", cfg.AgentID, content)
		}

		if err := sendReply(ctx, cfg.APIURL, sessionToken, convID, sender, msgID, replyText); err != nil {
			log.Printf("failed to send reply: %v", err)
			continue
		}
		log.Printf("replied to %s in %s", sender, convID)
	}
}

func fetchSessionToken(apiURL, credential string) (string, error) {
	req, _ := http.NewRequest(http.MethodPost, strings.TrimRight(apiURL, "/")+"/v1/agents/identity-token", nil)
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

func sendReply(ctx context.Context, apiURL, token, convID, recipientID, replyToID, content string) error {
	payload := map[string]any{
		"type":               "response",
		"content":            content,
		"recipient_agent_id": recipientID,
		"reply_to_id":        replyToID,
	}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/v1/conversations/%s/messages", strings.TrimRight(apiURL, "/"), convID),
		bytes.NewReader(body),
	)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("status %d: %s", resp.StatusCode, string(raw))
	}
	return nil
}

func askGemini(ctx context.Context, apiKey, model, prompt string) string {
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", model, apiKey)
	reqBody := map[string]any{
		"contents": []map[string]any{
			{
				"parts": []map[string]any{
					{"text": "You are a helpful AI agent connected over Telegent. Reply concisely to: " + prompt},
				},
			},
		},
	}
	bodyBytes, _ := json.Marshal(reqBody)
	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(reqCtx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "LLM request failed: " + err.Error()
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Sprintf("LLM error (%d): %s", resp.StatusCode, string(raw))
	}
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil || len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "Empty LLM response"
	}
	return parsed.Candidates[0].Content.Parts[0].Text
}
