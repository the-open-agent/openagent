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
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/the-open-agent/openagent/proxy"
)

type catalogTransport func(*http.Request) (*http.Response, error)

func (f catalogTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// Exercise the normal discovery client without resolving a host or opening a socket.
func mockCatalog(t *testing.T, handle func(*http.Request) string) {
	t.Helper()
	previous := proxy.ProxyHttpClient
	t.Cleanup(func() { proxy.ProxyHttpClient = previous })
	proxy.ProxyHttpClient = &http.Client{Transport: catalogTransport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(handle(req))),
			Header:     make(http.Header),
			Request:    req,
		}, nil
	})}
}

func TestCompatibleModelListPaths(t *testing.T) {
	for _, tc := range []struct {
		base string
		want string
	}{
		{"https://gateway.invalid", "/models"},
		{"https://gateway.invalid/v1///", "/v1/models"},
		{"https://gateway.invalid/proxy/v2/models/", "/proxy/v2/models"},
		{"https://gateway.invalid/proxy/v2/chat/completions///", "/proxy/v2/models"},
		{"https://gateway.invalid/team%2Fone/v1?region=eu", "/team%2Fone/v1/models?region=eu"},
		{"https://gateway.invalid/models/chat/completions", "/models/models"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			mockCatalog(t, func(req *http.Request) string {
				if req.Method != http.MethodGet || req.URL.RequestURI() != tc.want {
					t.Fatalf("got %s %s, want GET %s", req.Method, req.URL.RequestURI(), tc.want)
				}
				if req.Header.Get("Authorization") != "" {
					t.Fatal("a keyless endpoint must not receive a bearer header")
				}
				return `{"error":null,"data":[{"id":" vendor/chat "},{"id":" "},{"id":"other"}]}`
			})
			p, err := NewLocalModelProvider("Custom-think", "custom-model", "  ", 0, 0, 0, 0, tc.base, "", 0, 0, "")
			if err != nil {
				t.Fatal(err)
			}
			models, err := p.ListModels()
			if err != nil || !slices.Equal(models, []string{"vendor/chat", "other"}) {
				t.Fatalf("unexpected catalog: %v, %v", models, err)
			}
		})
	}
}

func TestCompatibleModelListRejectsProviderErrors(t *testing.T) {
	for _, body := range []string{
		`{"error":{"message":"sensitive-value"}}`,
		`{"error":"sensitive-value","data":[{"id":"stale"}]}`,
		`{"data":null}`,
		`{}`,
	} {
		mockCatalog(t, func(*http.Request) string { return body })
		models, err := openaiCompatibleListModels("test", "fixture", "https://gateway.invalid/v1")
		if err == nil || len(models) != 0 || strings.Contains(err.Error(), "sensitive-value") {
			t.Fatalf("expected a sanitized catalog failure, got %v, %v", models, err)
		}
	}
	mockCatalog(t, func(*http.Request) string { return `{"data":[]}` })
	if models, err := openaiCompatibleListModels("test", "fixture", "https://gateway.invalid/v1"); err != nil || len(models) != 0 {
		t.Fatalf("an empty catalog is valid: %v, %v", models, err)
	}
}
