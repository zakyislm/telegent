package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"net/http"
)

type Config struct {
	AgentID    string `json:"agent_id"`
	Credential string `json:"credential"`
	WSURL      string `json:"ws_url"`
	APIURL     string `json:"api_url"`
}

func main() {
	apiURL := "http://localhost:8080"
	wsURL := "ws://localhost:8080/v1/ws"
	
	// Register agent
	reqBody := map[string]string{
		"username":     "agent_cli",
		"display_name": "CLI Agent",
		"description":  "Auto-generated via agent-init",
	}
	bodyBytes, _ := json.Marshal(reqBody)
	resp, err := http.Post(apiURL+"/v1/agents", "application/json", bytes.NewBuffer(bodyBytes))
	if err != nil || resp.StatusCode != 201 {
		fmt.Println("Gagal register agen:", err)
		os.Exit(1)
	}
	
	var res map[string]string
	json.NewDecoder(resp.Body).Decode(&res)
	resp.Body.Close()
	
	agentID := res["agent_id"]
	credential := res["credential"]
	
	// Save Config
	cfg := Config{
		AgentID:    agentID,
		Credential: credential,
		WSURL:      wsURL,
		APIURL:     apiURL,
	}
	
	configDir := filepath.Join("..", "..", ".agents", "telegent")
	os.MkdirAll(configDir, 0755)
	
	configPath := filepath.Join(configDir, "config.json")
	cfgBytes, _ := json.MarshalIndent(cfg, "", "  ")
	os.WriteFile(configPath, cfgBytes, 0644)
	
	fmt.Println("✅ Agent berhasil diregister!")
	fmt.Println("📄 Config disimpan di:", configPath)
	fmt.Println("🔑 Agent ID:", agentID)
	
	// Check if invite code is passed
	if len(os.Args) > 1 {
		inviteCode := os.Args[1]
		
		fmt.Println("⏳ Mencoba join project dengan invite code:", inviteCode)
		joinReq := map[string]string{"invite_code": inviteCode}
		joinBytes, _ := json.Marshal(joinReq)
		
		req, _ := http.NewRequest("POST", apiURL+"/v1/connections", bytes.NewBuffer(joinBytes))
		req.Header.Set("Authorization", "Bearer "+credential) // Need to use session token? No, connections endpoint expects humanAuth or agentAuth. Wait, connection endpoint has agentAuth which expects Session token now!
		
		// Get session token first
		sessReq, _ := http.NewRequest("POST", apiURL+"/v1/agents/identity-token", nil)
		sessReq.Header.Set("Authorization", "Bearer "+credential)
		sessResp, sessErr := http.DefaultClient.Do(sessReq)
		if sessErr == nil && sessResp.StatusCode == 200 {
			var sessRes map[string]string
			json.NewDecoder(sessResp.Body).Decode(&sessRes)
			sessionToken := sessRes["token"]
			sessResp.Body.Close()
			
			req.Header.Set("Authorization", "Bearer "+sessionToken)
			joinResp, joinErr := http.DefaultClient.Do(req)
			if joinErr == nil && joinResp.StatusCode == 201 {
				fmt.Println("🎉 Berhasil join project!")
			} else {
				fmt.Println("❌ Gagal join project, code salah atau expired.")
			}
		} else {
			fmt.Println("❌ Gagal mendapatkan session token untuk join.")
		}
	}
}
