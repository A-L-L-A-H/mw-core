package hooks

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type aiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type aiChatRequest struct {
	Model               string      `json:"model"`
	Messages            []aiMessage `json:"messages"`
	Stream              bool        `json:"stream,omitempty"`
	Temperature         *float64    `json:"temperature,omitempty"`
	MaxTokens           int         `json:"max_tokens,omitempty"`
	MaxCompletionTokens int         `json:"max_completion_tokens,omitempty"`
}

type aiProviderConfig struct {
	Slug      string
	Kind      string
	BaseURL   string
	Models    []string
	Accounts  []aiAccountConfig
	Enabled   bool
	TimeoutMs int
}

type aiAccountConfig struct {
	ID      string `json:"id"`
	APIKey  string `json:"apiKey"`
	Enabled *bool  `json:"enabled,omitempty"`
}

func buildUpstreamHTTPRequest(p aiProviderConfig, acc aiAccountConfig, model string, req aiChatRequest, stream bool) (*http.Request, error) {
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = req.MaxCompletionTokens
	}
	if maxTokens <= 0 {
		maxTokens = 1024
	}
	base := strings.TrimRight(p.BaseURL, "/")

	var targetURL string
	var payload map[string]any
	headers := map[string]string{"Content-Type": "application/json"}
	if stream {
		headers["Accept"] = "text/event-stream"
	} else {
		headers["Accept"] = "application/json"
	}

	switch p.Kind {
	case "openai", "ollama":
		path := "/v1/chat/completions"
		if strings.HasSuffix(base, "/v1") {
			path = "/chat/completions"
		}
		targetURL = base + path
		if acc.APIKey != "" {
			headers["Authorization"] = "Bearer " + acc.APIKey
		}
		payload = map[string]any{
			"model": model, "messages": req.Messages, "max_tokens": maxTokens, "stream": stream,
		}
		if req.Temperature != nil {
			payload["temperature"] = *req.Temperature
		}

	case "anthropic":
		targetURL = base + "/v1/messages"
		if acc.APIKey != "" {
			headers["x-api-key"] = acc.APIKey
		}
		headers["anthropic-version"] = "2023-06-01"
		sys, turns := splitSystemAndTurns(req.Messages)
		payload = map[string]any{"model": model, "max_tokens": maxTokens, "messages": turns, "stream": stream}
		if sys != "" {
			payload["system"] = sys
		}

	case "gemini":
		action := "generateContent"
		if stream {
			action = "streamGenerateContent?alt=sse"
		}
		targetURL = fmt.Sprintf("%s/v1beta/models/%s:%s", base, url.PathEscape(model), action)
		if acc.APIKey != "" {
			headers["x-goog-api-key"] = acc.APIKey
		}
		sys, turns := splitSystemAndTurns(req.Messages)
		contents := make([]map[string]any, 0, len(turns))
		for _, t := range turns {
			role := "user"
			if t["role"] == "assistant" {
				role = "model"
			}
			contents = append(contents, map[string]any{
				"role": role, "parts": []map[string]any{{"text": t["content"]}},
			})
		}
		payload = map[string]any{
			"contents":         contents,
			"generationConfig": map[string]any{"maxOutputTokens": maxTokens},
		}
		if sys != "" {
			payload["systemInstruction"] = map[string]any{"parts": []map[string]any{{"text": sys}}}
		}

	default:
		return nil, fmt.Errorf("unsupported provider kind %q", p.Kind)
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequest(http.MethodPost, targetURL, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		httpReq.Header.Set(k, v)
	}
	return httpReq, nil
}

func splitSystemAndTurns(msgs []aiMessage) (string, []map[string]any) {
	var sys []string
	var turns []map[string]any
	for _, m := range msgs {
		if m.Role == "system" {
			if m.Content != "" {
				sys = append(sys, m.Content)
			}
			continue
		}
		role := "user"
		if m.Role == "assistant" {
			role = "assistant"
		}
		turns = append(turns, map[string]any{"role": role, "content": m.Content})
	}
	return strings.Join(sys, "\n\n"), turns
}

func normalizeProviderJSON(kind string, raw []byte, publicModel string) (map[string]any, error) {
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	content := ""
	var usage map[string]any

	switch kind {
	case "openai", "ollama":
		if choices, ok := data["choices"].([]any); ok && len(choices) > 0 {
			if first, ok := choices[0].(map[string]any); ok {
				if msg, ok := first["message"].(map[string]any); ok {
					content, _ = msg["content"].(string)
				}
			}
		}
		if u, ok := data["usage"].(map[string]any); ok {
			usage = u
		}
	case "anthropic":
		if blocks, ok := data["content"].([]any); ok {
			for _, b := range blocks {
				if bm, ok := b.(map[string]any); ok && bm["type"] == "text" {
					t, _ := bm["text"].(string)
					content += t
				}
			}
		}
		if u, ok := data["usage"].(map[string]any); ok {
			inTok, _ := u["input_tokens"].(float64)
			outTok, _ := u["output_tokens"].(float64)
			usage = map[string]any{"prompt_tokens": int(inTok), "completion_tokens": int(outTok), "total_tokens": int(inTok + outTok)}
		}
	case "gemini":
		if cands, ok := data["candidates"].([]any); ok && len(cands) > 0 {
			if c0, ok := cands[0].(map[string]any); ok {
				if cObj, ok := c0["content"].(map[string]any); ok {
					if parts, ok := cObj["parts"].([]any); ok {
						for _, p := range parts {
							if pm, ok := p.(map[string]any); ok {
								t, _ := pm["text"].(string)
								content += t
							}
						}
					}
				}
			}
		}
		if u, ok := data["usageMetadata"].(map[string]any); ok {
			inTok, _ := u["promptTokenCount"].(float64)
			outTok, _ := u["candidatesTokenCount"].(float64)
			usage = map[string]any{"prompt_tokens": int(inTok), "completion_tokens": int(outTok), "total_tokens": int(inTok + outTok)}
		}
	}

	out := map[string]any{
		"id":      fmt.Sprintf("dlbk-chatcmpl-%d", time.Now().UnixNano()),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   publicModel,
		"choices": []map[string]any{{
			"index": 0, "message": map[string]any{"role": "assistant", "content": content}, "finish_reason": "stop",
		}},
	}
	if usage != nil {
		out["usage"] = usage
	}
	return out, nil
}

func pipeTranslatedSSE(kind string, body io.Reader, w io.Writer, publicModel string) {
	flusher, _ := w.(http.Flusher)
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	streamID := fmt.Sprintf("dlbk-chatcmpl-%d", time.Now().UnixNano())
	sentDone := false

	emitChunk := func(deltaContent string, finish string) {
		delta := map[string]any{}
		if deltaContent != "" {
			delta["content"] = deltaContent
		}
		var fr any
		if finish != "" {
			fr = finish
		}
		chunk := map[string]any{
			"id": streamID, "object": "chat.completion.chunk", "created": time.Now().Unix(),
			"model": publicModel, "choices": []map[string]any{{"index": 0, "delta": delta, "finish_reason": fr}},
		}
		b, _ := json.Marshal(chunk)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", string(b))
		if flusher != nil {
			flusher.Flush()
		}
	}

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if raw == "[DONE]" {
			if !sentDone {
				sentDone = true
				_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
				if flusher != nil {
					flusher.Flush()
				}
			}
			continue
		}
		var parsed map[string]any
		if json.Unmarshal([]byte(raw), &parsed) != nil {
			continue
		}
		switch kind {
		case "openai", "ollama":
			parsed["id"] = streamID
			parsed["model"] = publicModel
			b, _ := json.Marshal(parsed)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", string(b))
			if flusher != nil {
				flusher.Flush()
			}
		case "anthropic":
			if parsed["type"] == "content_block_delta" {
				if d, ok := parsed["delta"].(map[string]any); ok {
					if t, _ := d["text"].(string); t != "" {
						emitChunk(t, "")
					}
				}
			} else if parsed["type"] == "message_stop" {
				emitChunk("", "stop")
			}
		case "gemini":
			if cands, ok := parsed["candidates"].([]any); ok && len(cands) > 0 {
				if c0, ok := cands[0].(map[string]any); ok {
					if cObj, ok := c0["content"].(map[string]any); ok {
						if parts, ok := cObj["parts"].([]any); ok {
							for _, p := range parts {
								if pm, ok := p.(map[string]any); ok {
									if t, _ := pm["text"].(string); t != "" {
										emitChunk(t, "")
									}
								}
							}
						}
					}
					if fr, _ := c0["finishReason"].(string); fr != "" {
						emitChunk("", "stop")
					}
				}
			}
		}
	}
	if !sentDone {
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		if flusher != nil {
			flusher.Flush()
		}
	}
}
