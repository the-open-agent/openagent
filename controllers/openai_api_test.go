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

package controllers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/beego/beego/context"
	"github.com/sashabaranov/go-openai"
	"github.com/the-open-agent/openagent/model"
)

func TestSendOpenAIResponseFinishReason(t *testing.T) {
	cases := []struct {
		name             string
		stream           bool
		stopReason       string
		wantFinishReason openai.FinishReason
	}{
		{
			name:             "non-streaming end_turn",
			stream:           false,
			stopReason:       "end_turn",
			wantFinishReason: openai.FinishReasonStop,
		},
		{
			name:             "non-streaming max_tokens",
			stream:           false,
			stopReason:       "max_tokens",
			wantFinishReason: openai.FinishReasonLength,
		},
		{
			name:             "streaming end_turn",
			stream:           true,
			stopReason:       "end_turn",
			wantFinishReason: openai.FinishReasonStop,
		},
		{
			name:             "streaming max_tokens",
			stream:           true,
			stopReason:       "max_tokens",
			wantFinishReason: openai.FinishReasonLength,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/chat/completions", nil)
			rec := httptest.NewRecorder()
			ctx := context.NewContext()
			ctx.Reset(rec, req)

			var c ApiController
			c.Init(ctx, "ApiController", "ChatCompletions", &c)

			openaiReq := openai.ChatCompletionRequest{
				Model:  "claude-sonnet-4-6",
				Stream: tc.stream,
			}
			writer := newOpenAIWriter(c.Ctx.ResponseWriter, openaiReq, "req-test")
			if _, err := writer.Write([]byte("event: message\ndata: hello\n\n")); err != nil {
				t.Fatalf("writer.Write() error: %v", err)
			}

			modelResult := &model.ModelResult{
				PromptTokenCount:   12,
				ResponseTokenCount: 34,
				TotalTokenCount:    46,
				StopReason:         tc.stopReason,
			}
			c.sendOpenAIResponse(writer, openaiReq, "req-test", modelResult)

			if !tc.stream {
				var resp openai.ChatCompletionResponse
				if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
					t.Fatalf("unmarshal response %q: %v", rec.Body.String(), err)
				}
				if len(resp.Choices) != 1 {
					t.Fatalf("len(choices) = %d, want 1", len(resp.Choices))
				}
				if resp.Choices[0].FinishReason != tc.wantFinishReason {
					t.Fatalf("finish_reason = %q, want %q", resp.Choices[0].FinishReason, tc.wantFinishReason)
				}
				if resp.Choices[0].Message.Content != "hello" {
					t.Fatalf("content = %q, want %q", resp.Choices[0].Message.Content, "hello")
				}
				if resp.Usage.PromptTokens != 12 || resp.Usage.CompletionTokens != 34 || resp.Usage.TotalTokens != 46 {
					t.Fatalf("usage = %+v, want (12, 34, 46)", resp.Usage)
				}
				return
			}

			body := rec.Body.String()
			if !strings.HasSuffix(body, "data: [DONE]\n\n") {
				t.Fatalf("stream body %q does not end with [DONE]", body)
			}

			var sawFinish bool
			var sawUsage bool
			for _, block := range strings.Split(body, "\n\n") {
				line := strings.TrimPrefix(strings.TrimSpace(block), "data: ")
				if line == "" || line == "[DONE]" {
					continue
				}
				var chunk openai.ChatCompletionStreamResponse
				if err := json.Unmarshal([]byte(line), &chunk); err != nil {
					t.Fatalf("unmarshal stream chunk %q: %v", line, err)
				}
				if len(chunk.Choices) == 1 && chunk.Choices[0].FinishReason != "" {
					if chunk.Choices[0].FinishReason != tc.wantFinishReason {
						t.Fatalf("stream finish_reason = %q, want %q", chunk.Choices[0].FinishReason, tc.wantFinishReason)
					}
					sawFinish = true
				}
				if chunk.Usage != nil {
					if chunk.Usage.PromptTokens != 12 || chunk.Usage.CompletionTokens != 34 || chunk.Usage.TotalTokens != 46 {
						t.Fatalf("stream usage = %+v, want (12, 34, 46)", chunk.Usage)
					}
					sawUsage = true
				}
			}
			if !sawFinish {
				t.Fatalf("stream body %q missing finish_reason chunk", body)
			}
			if !sawUsage {
				t.Fatalf("stream body %q missing usage chunk", body)
			}
		})
	}
}
