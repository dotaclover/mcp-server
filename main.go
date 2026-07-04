package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

var port = flag.String("port", "9091", "HTTP port to listen on")

func main() {
	flag.Parse()
	
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", handleMCP)
	mux.HandleFunc("/health", handleHealth)
	
	addr := ":" + *port
	fmt.Printf("ACFlow MCP Server listening on http://127.0.0.1%s/mcp\n", addr)
	fmt.Printf("Health check: http://127.0.0.1%s/health\n", addr)
	
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "ok",
		"server": "acflow-mcp-server",
		"tools":  []string{"now", "text_stats"},
	})
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id,omitempty"`
	Result  interface{} `json:"result,omitempty"`
	Error   interface{} `json:"error,omitempty"`
}

func handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	
	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeMCP(w, rpcResponse{
			JSONRPC: "2.0",
			Error:   map[string]interface{}{"code": -32700, "message": "parse error"},
		})
		return
	}
	
	if req.Method == "notifications/initialized" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	
	var result interface{}
	var rpcErr interface{}
	
	switch req.Method {
	case "initialize":
		result = map[string]interface{}{
			"protocolVersion": "2024-11-05",
			"serverInfo": map[string]string{
				"name":    "acflow-mcp-server",
				"version": "1.0.0",
			},
			"capabilities": map[string]interface{}{
				"tools": map[string]bool{"listChanged": false},
			},
		}
		
	case "tools/list":
		result = map[string]interface{}{
			"tools": []map[string]interface{}{
				{
					"name":        "now",
					"description": "Return current server time in RFC 3339 format.",
					"inputSchema": map[string]interface{}{
						"type":       "object",
						"properties": map[string]interface{}{},
					},
				},
				{
					"name":        "text_stats",
					"description": "Count characters, words, and lines for a text snippet.",
					"inputSchema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"text": map[string]string{
								"type":        "string",
								"description": "Text to analyze",
							},
						},
						"required": []string{"text"},
					},
				},
			},
		}
		
	case "tools/call":
		result, rpcErr = callTool(req.Params)
		
	default:
		rpcErr = map[string]interface{}{
			"code":    -32601,
			"message": "method not found",
		}
	}
	
	writeMCP(w, rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  result,
		Error:   rpcErr,
	})
}

func callTool(raw json.RawMessage) (interface{}, interface{}) {
	var params struct {
		Name      string                 `json:"name"`
		Arguments map[string]interface{} `json:"arguments"`
	}
	
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, map[string]interface{}{
			"code":    -32602,
			"message": err.Error(),
		}
	}
	
	switch params.Name {
	case "now":
		return mcpText(time.Now().Format(time.RFC3339)), nil
		
	case "text_stats":
		text, _ := params.Arguments["text"].(string)
		stats := map[string]interface{}{
			"chars": len([]rune(text)),
			"words": len(strings.Fields(text)),
			"lines": len(strings.Split(text, "\n")),
		}
		data, _ := json.Marshal(stats)
		return mcpText(string(data)), nil
		
	default:
		return nil, map[string]interface{}{
			"code":    -32602,
			"message": "unknown tool",
		}
	}
}

func mcpText(text string) map[string]interface{} {
	return map[string]interface{}{
		"content": []map[string]string{
			{"type": "text", "text": text},
		},
		"isError": false,
	}
}

func writeMCP(w http.ResponseWriter, resp rpcResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(resp)
}
