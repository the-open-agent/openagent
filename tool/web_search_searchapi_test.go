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

package tool

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const searchApiTestBody = `{"search_metadata":{"id":"s","status":"Success"},"organic_results":[
	{"position":1,"title":"First","link":"https://docs.example.com/a","domain":"docs.example.com","snippet":"alpha &amp; more"},
	{"position":2,"title":"","link":"https://example.com/skip","domain":"example.com"},
	{"position":3,"title":"Second","link":"https://www.google.com/goto?url=abc","link_token":"abc","domain":"example.org","snippet":"beta"},
	{"position":4,"title":"Third","link":"https://www.google.com/goto?url=def","link_token":"def"},
	{"position":5,"title":"Fourth","link":"https://example.net/d"}
]}`

func newSearchApiTestServer(t *testing.T, status int, body string, check func(r *http.Request)) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if check != nil {
			check(r)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestParseWebSearchEngineSearchApi(t *testing.T) {
	engine, err := parseWebSearchEngine("SearchApi")
	if err != nil || engine != webSearchEngineSearchApi {
		t.Fatalf("parseWebSearchEngine(SearchApi) = %q, %v", engine, err)
	}
}

func TestRunSearchApiSearch(t *testing.T) {
	server := newSearchApiTestServer(t, http.StatusOK, searchApiTestBody, func(r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.URL.Query().Encode(); got != "engine=google&gl=us&hl=zh-cn&q=open+agent" {
			t.Errorf("query = %s", got)
		}
	})

	params := webSearchParams{Query: "open agent", Count: 10, Language: "zh", Country: "US"}
	results, err := runSearchApiSearch(context.Background(), params, " test-key ", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}

	want := []webSearchResult{
		{Title: "First", URL: "https://docs.example.com/a", Snippet: "alpha & more", SiteName: "docs.example.com"},
		{Title: "Second", URL: "https://www.google.com/goto?url=abc", Snippet: "beta", SiteName: "example.org"},
		{Title: "Third", URL: "https://www.google.com/goto?url=def"},
		{Title: "Fourth", URL: "https://example.net/d", SiteName: "example.net"},
	}
	if len(results) != len(want) {
		t.Fatalf("got %d results, want %d: %+v", len(results), len(want), results)
	}
	for i := range want {
		if results[i] != want[i] {
			t.Errorf("results[%d] = %+v, want %+v", i, results[i], want[i])
		}
	}

	params.Count = 2
	results, err = runSearchApiSearch(context.Background(), params, "test-key", server.URL, server.Client())
	if err != nil || len(results) != 2 {
		t.Fatalf("got %d results, %v, want 2", len(results), err)
	}
}

func TestRunSearchApiSearchErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"unauthorized", http.StatusUnauthorized, `{"error":"Invalid API key."}`, "HTTP 401"},
		{"error in a 200", http.StatusOK, `{"error":"Something broke."}`, "SearchApi returned an error: Something broke."},
		{"object error in a 200", http.StatusOK, `{"error":{"code":7}}`, "SearchApi returned an error: "},
		{"no results", http.StatusOK, `{"search_metadata":{"id":"s"},"error":"Google didn't return any results."}`, "SearchApi returned no results"},
		{"no organic results", http.StatusOK, `{"search_metadata":{"id":"s"}}`, "SearchApi returned no results"},
		{"unknown shape", http.StatusOK, `{}`, "SearchApi returned an unexpected response"},
		{"no usable row", http.StatusOK, `{"search_metadata":{"id":"s"},"organic_results":[{"position":1}]}`, "SearchApi returned an unexpected response"},
		{"not JSON", http.StatusOK, `<html>`, "invalid character"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := newSearchApiTestServer(t, test.status, test.body, nil)
			_, err := runSearchApiSearch(context.Background(), webSearchParams{Query: "q", Count: 5}, "test-key", server.URL, server.Client())
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("err = %v, want %q", err, test.want)
			}
			if strings.Contains(err.Error(), "test-key") {
				t.Errorf("error leaks the API key: %v", err)
			}
		})
	}
}

func TestRunSearchApiSearchRequiresKey(t *testing.T) {
	server := newSearchApiTestServer(t, http.StatusOK, searchApiTestBody, func(r *http.Request) {
		t.Error("request sent without an API key")
	})
	if _, err := runSearchApiSearch(context.Background(), webSearchParams{Query: "q", Count: 5}, " ", server.URL, server.Client()); err == nil {
		t.Fatal("expected an error without an API key")
	}
}

func TestSearchApiLanguage(t *testing.T) {
	for language, want := range map[string]string{
		"en": "en", "en-GB": "en", "zh": "zh-cn", "zh_CN": "zh-cn", "zh-Hant": "zh-tw", "zh-HK": "zh-tw",
		"he": "iw", "pt-BR": "pt-br", "pt": "pt", "es-419": "es-419", "es-MX": "es",
	} {
		if got := searchApiLanguage(language); got != want {
			t.Errorf("searchApiLanguage(%q) = %q, want %q", language, got, want)
		}
	}
}

// TestRunSearchApiSearchLive hits the real API. Opt in with SEARCHAPI_API_KEY.
func TestRunSearchApiSearchLive(t *testing.T) {
	apiKey := os.Getenv("SEARCHAPI_API_KEY")
	if apiKey == "" {
		t.Skip("set SEARCHAPI_API_KEY to run against www.searchapi.io")
	}
	results, err := runSearchApiSearch(context.Background(), webSearchParams{Query: "Go programming language", Count: 3, Language: "zh", Country: "us"}, apiKey, "", webSearchHTTPClient)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 {
		t.Fatalf("got %d results, want 3", len(results))
	}
	for _, result := range results {
		t.Logf("%s (%s) %s", result.Title, result.SiteName, result.URL)
	}
}
