package model

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/the-open-agent/openagent/proxy"
)

type claudeHistoryTransport struct {
	testing *testing.T
	roles   []string
	texts   []string
	calls   int
}

func (transport *claudeHistoryTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	transport.calls++
	var payload struct {
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
		transport.testing.Fatalf("decode Claude request: %v", err)
	}
	var roles, texts []string
	for _, message := range payload.Messages {
		roles = append(roles, message.Role)
		if len(message.Content) != 1 {
			transport.testing.Fatalf("message content = %#v, want one text block", message.Content)
		}
		texts = append(texts, message.Content[0].Text)
	}
	if !reflect.DeepEqual(roles, transport.roles) {
		transport.testing.Errorf("request roles = %v, want %v", roles, transport.roles)
	}
	if !reflect.DeepEqual(texts, transport.texts) {
		transport.testing.Errorf("request texts = %v, want %v", texts, transport.texts)
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(
			"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"test-message\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[],\"model\":\"claude-haiku-4-5\",\"usage\":{\"input_tokens\":12,\"output_tokens\":0}}}\n\n" +
				"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":3}}\n\n" +
				"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")),
		Request: request,
	}, nil
}

func TestClaudeHistoryRoles(t *testing.T) {
	originalClient := proxy.ProxyHttpClient
	t.Cleanup(func() { proxy.ProxyHttpClient = originalClient })

	tests := []struct {
		name    string
		history []*RawMessage
		roles   []string
		texts   []string
	}{
		{
			name:  "first question",
			roles: []string{"user"},
			texts: []string{"current question"},
		},
		{
			name: "previous conversation",
			history: []*RawMessage{
				{Author: "AI", Text: "previous answer"},
				{Author: "alice", Text: "previous question"},
			},
			roles: []string{"user", "assistant", "user"},
			texts: []string{"previous question", "previous answer", "current question"},
		},
		{
			name: "multiple conversations and users",
			history: []*RawMessage{
				{Author: "AI", Text: "second answer"},
				{Author: "bob", Text: "second question"},
				{Author: "AI", Text: "first answer"},
				{Author: "alice", Text: "first question"},
			},
			roles: []string{"user", "assistant", "user", "assistant", "user"},
			texts: []string{"first question", "first answer", "second question", "second answer", "current question"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transport := &claudeHistoryTransport{testing: t, roles: test.roles, texts: test.texts}
			proxy.ProxyHttpClient = &http.Client{Transport: transport}
			provider, err := NewClaudeModelProvider("claude-haiku-4-5", "test-key", false, 0)
			if err != nil {
				t.Fatal(err)
			}
			result, err := provider.QueryText("current question", httptest.NewRecorder(), test.history, "", nil, nil, "en")
			if err != nil {
				t.Fatal(err)
			}
			if transport.calls != 1 {
				t.Errorf("HTTP calls = %d, want 1", transport.calls)
			}
			if result.PromptTokenCount != 12 || result.ResponseTokenCount != 3 || result.TotalTokenCount != 15 {
				t.Errorf("stream usage = %#v, want 12 input and 3 output tokens", result)
			}
		})
	}
}
