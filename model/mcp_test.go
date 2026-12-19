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
	"io"
	"net/http/httptest"
	"testing"

	"github.com/sashabaranov/go-openai"
	"github.com/the-open-agent/openagent/mcp"
	"github.com/the-open-agent/openagent/tool"
)

type scriptedToolResponse struct {
	result    *ModelResult
	toolCalls []openai.ToolCall
}

type fakeToolModelProvider struct {
	calls     int
	responses []scriptedToolResponse
}

func (f *fakeToolModelProvider) GetPricing() string {
	return ""
}

func (f *fakeToolModelProvider) ListModels() ([]string, error) {
	return nil, nil
}

func (f *fakeToolModelProvider) QueryText(question string, writer io.Writer, history []*RawMessage, prompt string, knowledgeMessages []*RawMessage, toolSession *ToolSession, lang string) (*ModelResult, error) {
	if f.calls >= len(f.responses) {
		return &ModelResult{}, nil
	}
	step := f.responses[f.calls]
	f.calls++
	if toolSession != nil && toolSession.ToolMessages != nil {
		toolSession.ToolMessages.ToolCalls = step.toolCalls
	}
	resCopy := *step.result
	return &resCopy, nil
}

func TestQueryTextWithToolsAccumulatesUsageAndPrice(t *testing.T) {
	t.Run("no tool calls", func(t *testing.T) {
		provider := &fakeToolModelProvider{
			responses: []scriptedToolResponse{
				{
					result: &ModelResult{
						PromptTokenCount:   10,
						ResponseTokenCount: 20,
						TotalTokenCount:    30,
						TotalPrice:         0.001,
						Currency:           "USD",
						StopReason:         "end_turn",
					},
				},
			},
		}
		session := &ToolSession{
			McpToolSet:   &mcp.ToolSet{},
			ToolMessages: &ToolMessages{},
		}

		res, err := QueryTextWithTools(provider, "hello", httptest.NewRecorder(), nil, "", nil, session, "en")
		if err != nil {
			t.Fatalf("QueryTextWithTools() error: %v", err)
		}
		if provider.calls != 1 {
			t.Fatalf("provider.calls = %d, want 1", provider.calls)
		}
		if res.PromptTokenCount != 10 || res.ResponseTokenCount != 20 || res.TotalTokenCount != 30 {
			t.Fatalf("tokens = (%d, %d, %d), want (10, 20, 30)", res.PromptTokenCount, res.ResponseTokenCount, res.TotalTokenCount)
		}
		if res.TotalPrice != 0.001 {
			t.Fatalf("TotalPrice = %v, want 0.001", res.TotalPrice)
		}
		if res.Currency != "USD" || res.StopReason != "end_turn" {
			t.Fatalf("currency/stopReason = (%q, %q), want (\"USD\", \"end_turn\")", res.Currency, res.StopReason)
		}
	})

	t.Run("multiple tool rounds", func(t *testing.T) {
		provider := &fakeToolModelProvider{
			responses: []scriptedToolResponse{
				{
					result: &ModelResult{
						PromptTokenCount:   100,
						ResponseTokenCount: 40,
						TotalTokenCount:    140,
						TotalPrice:         0.0012,
						Currency:           "USD",
						StopReason:         "tool_use",
					},
					toolCalls: []openai.ToolCall{
						{
							ID:   "call_1",
							Type: "function",
							Function: openai.FunctionCall{
								Name:      "dummy",
								Arguments: "{}",
							},
						},
					},
				},
				{
					result: &ModelResult{
						PromptTokenCount:   200,
						ResponseTokenCount: 60,
						TotalTokenCount:    260,
						TotalPrice:         0.0023,
						Currency:           "USD",
						StopReason:         "tool_use",
					},
					toolCalls: []openai.ToolCall{
						{
							ID:   "call_2",
							Type: "function",
							Function: openai.FunctionCall{
								Name:      "dummy",
								Arguments: "{}",
							},
						},
					},
				},
				{
					result: &ModelResult{
						PromptTokenCount:   300,
						ResponseTokenCount: 80,
						TotalTokenCount:    380,
						TotalPrice:         0.0034,
						Currency:           "USD",
						StopReason:         "end_turn",
					},
				},
			},
		}
		session := &ToolSession{
			McpToolSet:   &mcp.ToolSet{},
			ToolMessages: &ToolMessages{},
		}

		res, err := QueryTextWithTools(provider, "run tools", httptest.NewRecorder(), nil, "", nil, session, "en")
		if err != nil {
			t.Fatalf("QueryTextWithTools() error: %v", err)
		}
		if provider.calls != 3 {
			t.Fatalf("provider.calls = %d, want 3", provider.calls)
		}
		if res.PromptTokenCount != 600 || res.ResponseTokenCount != 180 || res.TotalTokenCount != 780 {
			t.Fatalf("tokens = (%d, %d, %d), want (600, 180, 780)", res.PromptTokenCount, res.ResponseTokenCount, res.TotalTokenCount)
		}
		wantPrice := AddPrices(AddPrices(0.0012, 0.0023), 0.0034)
		if res.TotalPrice != wantPrice {
			t.Fatalf("TotalPrice = %v, want %v", res.TotalPrice, wantPrice)
		}
		if res.Currency != "USD" || res.StopReason != "end_turn" {
			t.Fatalf("currency/stopReason = (%q, %q), want (\"USD\", \"end_turn\")", res.Currency, res.StopReason)
		}
	})

	t.Run("tool error recovery round", func(t *testing.T) {
		provider := &fakeToolModelProvider{
			responses: []scriptedToolResponse{
				{
					result: &ModelResult{
						PromptTokenCount:   10,
						ResponseTokenCount: 5,
						TotalTokenCount:    15,
						TotalPrice:         0.0001,
						Currency:           "USD",
						StopReason:         "tool_use",
					},
					toolCalls: []openai.ToolCall{
						{
							ID:   "call_missing",
							Type: "function",
							Function: openai.FunctionCall{
								Name:      "missing_tool",
								Arguments: "{}",
							},
						},
					},
				},
				{
					result: &ModelResult{
						PromptTokenCount:   20,
						ResponseTokenCount: 10,
						TotalTokenCount:    30,
						TotalPrice:         0.0002,
						Currency:           "USD",
						StopReason:         "end_turn",
					},
				},
				{
					result: &ModelResult{
						PromptTokenCount:   30,
						ResponseTokenCount: 15,
						TotalTokenCount:    45,
						TotalPrice:         0.0003,
						Currency:           "USD",
						StopReason:         "max_tokens",
					},
				},
			},
		}
		session := &ToolSession{
			McpToolSet: &mcp.ToolSet{
				BuiltinTools: tool.NewToolRegistry(),
			},
			ToolMessages: &ToolMessages{},
		}

		res, err := QueryTextWithTools(provider, "recover", httptest.NewRecorder(), nil, "", nil, session, "en")
		if err != nil {
			t.Fatalf("QueryTextWithTools() error: %v", err)
		}
		if provider.calls != 3 {
			t.Fatalf("provider.calls = %d, want 3", provider.calls)
		}
		if res.PromptTokenCount != 60 || res.ResponseTokenCount != 30 || res.TotalTokenCount != 90 {
			t.Fatalf("tokens = (%d, %d, %d), want (60, 30, 90)", res.PromptTokenCount, res.ResponseTokenCount, res.TotalTokenCount)
		}
		wantPrice := AddPrices(AddPrices(0.0001, 0.0002), 0.0003)
		if res.TotalPrice != wantPrice {
			t.Fatalf("TotalPrice = %v, want %v", res.TotalPrice, wantPrice)
		}
		if res.Currency != "USD" || res.StopReason != "max_tokens" {
			t.Fatalf("currency/stopReason = (%q, %q), want (\"USD\", \"max_tokens\")", res.Currency, res.StopReason)
		}
		if !res.IsTruncated() {
			t.Fatal("expected IsTruncated() == true when final round ended with max_tokens")
		}
	})
}
