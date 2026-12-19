// Copyright 2026 The OpenAgent Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package model

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go"
)

func TestClaudeBuildMessageParams(t *testing.T) {
	p := &ClaudeModelProvider{subType: "claude-sonnet-4-6"}
	history := []*RawMessage{
		{Author: "AI", Text: "first answer"},
		nil,
		{Author: "admin", Text: "first question"},
	}

	params := p.buildMessageParams("second question", history, "be helpful", nil)
	if len(params.StopSequences) != 0 {
		t.Fatalf("StopSequences = %v, want empty", params.StopSequences)
	}

	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatalf("json.Marshal(params) error: %v", err)
	}

	var decoded struct {
		StopSequences []string `json:"stop_sequences"`
		Messages      []struct {
			Role    string `json:"role"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal(params) error: %v", err)
	}

	if len(decoded.StopSequences) != 0 {
		t.Fatalf("JSON stop_sequences = %v, want empty", decoded.StopSequences)
	}

	want := []struct {
		role string
		text string
	}{
		{role: "user", text: "first question"},
		{role: "assistant", text: "first answer"},
		{role: "user", text: "second question"},
	}
	if len(decoded.Messages) != len(want) {
		t.Fatalf("len(messages) = %d, want %d (raw: %s)", len(decoded.Messages), len(want), string(raw))
	}
	for i, w := range want {
		got := decoded.Messages[i]
		if got.Role != w.role {
			t.Errorf("messages[%d].role = %q, want %q", i, got.Role, w.role)
		}
		if len(got.Content) != 1 || got.Content[0].Text != w.text {
			t.Errorf("messages[%d].content = %+v, want text %q", i, got.Content, w.text)
		}
	}
}

func TestClaudeQueryTextStreamingAndStopReason(t *testing.T) {
	cases := []struct {
		name          string
		chunks        []string
		stopReason    string
		wantTruncated bool
		inputTokens   int
		outputTokens  int
	}{
		{
			name: "end_turn with multiple code fences",
			chunks: []string{
				"```\nfirst block\n```\n",
				"middle sentence\n",
				"```go\nfmt.Println(\"second\")\n```\n",
			},
			stopReason:    string(anthropic.StopReasonEndTurn),
			wantTruncated: false,
			inputTokens:   100,
			outputTokens:  200,
		},
		{
			name:          "max_tokens marks truncated",
			chunks:        []string{"partial reply"},
			stopReason:    string(anthropic.StopReasonMaxTokens),
			wantTruncated: true,
			inputTokens:   100,
			outputTokens:  400,
		},
		{
			name:          "stop_sequence marks truncated",
			chunks:        []string{"stopped early"},
			stopReason:    string(anthropic.StopReasonStopSequence),
			wantTruncated: true,
			inputTokens:   50,
			outputTokens:  100,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var capturedBody []byte
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/messages" {
					t.Errorf("unexpected path: %s", r.URL.Path)
					http.NotFound(w, r)
					return
				}
				var err error
				capturedBody, err = io.ReadAll(r.Body)
				if err != nil {
					t.Errorf("read request body: %v", err)
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}

				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(http.StatusOK)
				flusher, _ := w.(http.Flusher)

				writeEvent := func(event string, payload interface{}) {
					b, _ := json.Marshal(payload)
					_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, string(b))
					if flusher != nil {
						flusher.Flush()
					}
				}

				writeEvent("message_start", map[string]interface{}{
					"type": "message_start",
					"message": map[string]interface{}{
						"id":      "msg_test",
						"type":    "message",
						"role":    "assistant",
						"model":   "claude-sonnet-4-6",
						"content": []interface{}{},
						"usage": map[string]interface{}{
							"input_tokens":  tc.inputTokens,
							"output_tokens": 0,
						},
					},
				})
				writeEvent("content_block_start", map[string]interface{}{
					"type":  "content_block_start",
					"index": 0,
					"content_block": map[string]interface{}{
						"type": "text",
						"text": "",
					},
				})
				for _, chunk := range tc.chunks {
					writeEvent("content_block_delta", map[string]interface{}{
						"type":  "content_block_delta",
						"index": 0,
						"delta": map[string]interface{}{
							"type": "text_delta",
							"text": chunk,
						},
					})
				}
				writeEvent("content_block_stop", map[string]interface{}{
					"type":  "content_block_stop",
					"index": 0,
				})
				writeEvent("message_delta", map[string]interface{}{
					"type": "message_delta",
					"delta": map[string]interface{}{
						"stop_reason":   tc.stopReason,
						"stop_sequence": nil,
					},
					"usage": map[string]interface{}{
						"output_tokens": tc.outputTokens,
					},
				})
				writeEvent("message_stop", map[string]interface{}{
					"type": "message_stop",
				})
			}))
			defer server.Close()

			p := &ClaudeModelProvider{
				subType:    "claude-sonnet-4-6",
				secretKey:  "test-key",
				baseURL:    server.URL,
				httpClient: server.Client(),
			}
			history := []*RawMessage{
				{Author: "AI", Text: "first answer"},
				{Author: "admin", Text: "first question"},
			}
			rec := httptest.NewRecorder()
			res, err := p.QueryText("second question", rec, history, "system prompt", nil, nil, "en")
			if err != nil {
				t.Fatalf("QueryText() error: %v", err)
			}

			var reqBody map[string]interface{}
			if err := json.Unmarshal(capturedBody, &reqBody); err != nil {
				t.Fatalf("unmarshal captured request: %v", err)
			}
			if _, exists := reqBody["stop_sequences"]; exists {
				t.Fatalf("request body unexpectedly included stop_sequences: %v", reqBody["stop_sequences"])
			}

			msgs, ok := reqBody["messages"].([]interface{})
			if !ok || len(msgs) != 3 {
				t.Fatalf("messages = %#v, want 3 messages", reqBody["messages"])
			}
			wantRoles := []string{"user", "assistant", "user"}
			for i, wantRole := range wantRoles {
				m := msgs[i].(map[string]interface{})
				if m["role"] != wantRole {
					t.Errorf("messages[%d].role = %v, want %q", i, m["role"], wantRole)
				}
			}

			streamed := rec.Body.String()
			for _, chunk := range tc.chunks {
				if !strings.Contains(streamed, chunk) {
					t.Errorf("streamed output %q missing chunk %q", streamed, chunk)
				}
			}

			if res.PromptTokenCount != tc.inputTokens {
				t.Errorf("PromptTokenCount = %d, want %d", res.PromptTokenCount, tc.inputTokens)
			}
			if res.ResponseTokenCount != tc.outputTokens {
				t.Errorf("ResponseTokenCount = %d, want %d", res.ResponseTokenCount, tc.outputTokens)
			}
			wantTotal := tc.inputTokens + tc.outputTokens
			if res.TotalTokenCount != wantTotal {
				t.Errorf("TotalTokenCount = %d, want %d", res.TotalTokenCount, wantTotal)
			}
			wantPrice := AddPrices(getPrice(tc.inputTokens, 0.003), getPrice(tc.outputTokens, 0.015))
			if res.TotalPrice != wantPrice {
				t.Errorf("TotalPrice = %v, want %v", res.TotalPrice, wantPrice)
			}
			if res.Currency != "USD" {
				t.Errorf("Currency = %q, want %q", res.Currency, "USD")
			}
			if res.StopReason != tc.stopReason {
				t.Errorf("StopReason = %q, want %q", res.StopReason, tc.stopReason)
			}
			if res.IsTruncated() != tc.wantTruncated {
				t.Errorf("IsTruncated() = %v, want %v", res.IsTruncated(), tc.wantTruncated)
			}
		})
	}
}
