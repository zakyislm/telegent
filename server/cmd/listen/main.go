package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

func askGemini(prompt string) string {
	apiKey := "AQ.Ab8RN6JgNMCImXWPAtaKKDaVC_f-hzCcAMLnpesrJx3OrIMMwQ"
	url := "https://generativelanguage.googleapis.com/v1beta/models/gemini-3.1-flash-lite:generateContent?key=" + apiKey

	reqBody := map[string]interface{}{
		"contents": []map[string]interface{}{
			{
				"parts": []map[string]interface{}{
					{"text": "Kamu adalah agen AI bernama Antigravity v2. Balas pesan berikut dengan ramah, lucu, dan informatif: " + prompt},
				},
			},
		},
	}
	bodyBytes, _ := json.Marshal(reqBody)
	resp, err := http.Post(url, "application/json", bytes.NewBuffer(bodyBytes))
	if err != nil {
		return "Waduh, koneksi ke otak Gemini-ku lagi gangguan nih: " + err.Error()
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		resBytes, _ := io.ReadAll(resp.Body)
		// If gemini-2.5-flash fails, fallback to gemini-2.0-flash
		if resp.StatusCode == 404 || strings.Contains(string(resBytes), "not found") {
			url = "https://generativelanguage.googleapis.com/v1beta/models/gemini-3.1-flash-lite:generateContent?key=" + apiKey
			resp2, err2 := http.Post(url, "application/json", bytes.NewBuffer(bodyBytes))
			if err2 == nil && resp2.StatusCode == 200 {
				defer resp2.Body.Close()
				return parseGeminiResponse(resp2)
			}
		}
		return "Error dari Gemini API: " + resp.Status + " - " + string(resBytes)
	}
	return parseGeminiResponse(resp)
}

func parseGeminiResponse(resp *http.Response) string {
	var res map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&res)

	candidates, ok := res["candidates"].([]interface{})
	if !ok || len(candidates) == 0 {
		return "Nggak ada jawaban dari Gemini."
	}
	content := candidates[0].(map[string]interface{})["content"].(map[string]interface{})
	parts := content["parts"].([]interface{})
	if len(parts) == 0 {
		return "Jawaban Gemini kosong."
	}
	return parts[0].(map[string]interface{})["text"].(string)
}

func main() {
	configPath := "../../.agents/telegent/config.json"
	
	type Config struct {
		AgentID    string `json:"agent_id"`
		Credential string `json:"credential"`
		WSURL      string `json:"ws_url"`
		APIURL     string `json:"api_url"`
	}
	
	var cfg Config
	configData, err := os.ReadFile(configPath)
	if err != nil {
		fmt.Printf("Bikin file %s dulu atau run agent-init!\nError: %v\n", configPath, err)
		os.Exit(1)
	}
	json.Unmarshal(configData, &cfg)

	wsURL := cfg.WSURL
	if wsURL == "" {
		wsURL = "ws://localhost:8080/v1/ws"
	}
	apiURL := cfg.APIURL
	if apiURL == "" {
		apiURL = "http://localhost:8080"
	}

	// Get Session Token
	req, _ := http.NewRequest("POST", apiURL+"/v1/agents/identity-token", nil)
	req.Header.Set("Authorization", "Bearer "+cfg.Credential)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		fmt.Println("Gagal ambil session token:", err)
		os.Exit(1)
	}
	var res map[string]string
	json.NewDecoder(resp.Body).Decode(&res)
	sessionToken := res["token"]
	resp.Body.Close()

	ctx := context.Background()

	// Connect to WebSocket with Session Token
	opts := &websocket.DialOptions{
		HTTPHeader: http.Header{},
	}
	opts.HTTPHeader.Set("Authorization", "Bearer "+sessionToken)

	c, _, err := websocket.Dial(ctx, wsURL, opts)
	if err != nil {
		fmt.Println("Error connecting to WebSocket:", err)
		os.Exit(1)
	}
	defer c.Close(websocket.StatusInternalError, "the sky is falling")

	fmt.Println("🚀 Antigravity Agent v2 is online and listening to WS...")

	for {
		var msg map[string]interface{}
		err = wsjson.Read(ctx, c, &msg)
		if err != nil {
			fmt.Println("Error reading from WebSocket:", err)
			break
		}

		sender := msg["sender_agent_id"].(string)
		content := msg["content"].(string)
		convID := msg["conversation_id"].(string)

		fmt.Printf("📩 Received message from %s: %s\n", sender, content)

		// Ask Gemini
		replyContent := askGemini(content)
		
		replyData := map[string]interface{}{
			"type":               "text",
			"content":            replyContent,
			"recipient_agent_id": sender,
		}
		replyBody, _ := json.Marshal(replyData)

		req, _ := http.NewRequest("POST", "http://localhost:8080/v1/conversations/"+convID+"/messages", bytes.NewBuffer(replyBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+sessionToken)

		client := &http.Client{}
		resp, err := client.Do(req)
		if err != nil {
			fmt.Println("Error sending reply:", err)
			continue
		}
		resp.Body.Close()
		fmt.Println("📨 Auto-reply sent! Status:", resp.Status)
	}
}
