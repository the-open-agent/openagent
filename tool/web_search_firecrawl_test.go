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
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func newFirecrawlTestServer(t *testing.T, check func(r *http.Request, body firecrawlSearchRequest)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		raw, _ := io.ReadAll(r.Body)
		var body firecrawlSearchRequest
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("bad request body %q: %v", raw, err)
		}
		check(r, body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":{"web":[
			{"title":"First","url":"https://example.com/a","description":"alpha","position":1},
			{"title":"","url":"https://example.com/skip","description":"no title"},
			{"title":"Second","url":"https://docs.example.org/b","description":"beta"},
			{"title":"Third","url":"https://example.net/c","description":"gamma"}
		]}}`))
	}))
}

func TestParseWebSearchEngineFirecrawl(t *testing.T) {
	engine, err := parseWebSearchEngine("Firecrawl")
	if err != nil || engine != webSearchEngineFirecrawl {
		t.Fatalf("parseWebSearchEngine(Firecrawl) = %q, %v", engine, err)
	}
}

func TestRunFirecrawlSearchWithoutKey(t *testing.T) {
	server := newFirecrawlTestServer(t, func(r *http.Request, body firecrawlSearchRequest) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("request without key sent Authorization %q", got)
		}
		if body.Query != "openagent" || body.Limit != 2 {
			t.Errorf("body = %+v", body)
		}
	})
	defer server.Close()

	results, err := runFirecrawlSearch(context.Background(), webSearchParams{Query: "openagent", Count: 2}, "", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2 (untitled result skipped, then limited)", len(results))
	}
	if results[0].Title != "First" || results[0].Snippet != "alpha" || results[0].SiteName != "example.com" {
		t.Errorf("results[0] = %+v", results[0])
	}
	if results[1].URL != "https://docs.example.org/b" {
		t.Errorf("results[1] = %+v", results[1])
	}
}

func TestRunFirecrawlSearchWithKey(t *testing.T) {
	server := newFirecrawlTestServer(t, func(r *http.Request, body firecrawlSearchRequest) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("Authorization = %q, want Bearer test-key", got)
		}
	})
	defer server.Close()

	if _, err := runFirecrawlSearch(context.Background(), webSearchParams{Query: "q", Count: 5}, " test-key ", server.URL, server.Client()); err != nil {
		t.Fatal(err)
	}
}

func TestRunFirecrawlSearchHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"success":false,"error":"Unauthorized"}`))
	}))
	defer server.Close()

	if _, err := runFirecrawlSearch(context.Background(), webSearchParams{Query: "q", Count: 5}, "bad", server.URL, server.Client()); err == nil {
		t.Fatal("expected an error for HTTP 401")
	}
}

func TestRunFirecrawlSearchNoResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"data":{"web":[]}}`))
	}))
	defer server.Close()

	if _, err := runFirecrawlSearch(context.Background(), webSearchParams{Query: "q", Count: 5}, "", server.URL, server.Client()); err == nil {
		t.Fatal("expected an error when no results come back")
	}
}

// TestRunFirecrawlSearchLive hits the real endpoint. Opt in with
// FIRECRAWL_LIVE_TEST=1.
func TestRunFirecrawlSearchLive(t *testing.T) {
	if os.Getenv("FIRECRAWL_LIVE_TEST") == "" {
		t.Skip("set FIRECRAWL_LIVE_TEST=1 to run against api.firecrawl.dev")
	}
	results, err := runFirecrawlSearch(context.Background(), webSearchParams{Query: "Go programming language", Count: 3}, os.Getenv("FIRECRAWL_API_KEY"), "", webSearchHTTPClient)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 {
		t.Fatal("no results")
	}
	t.Logf("first result: %s %s", results[0].Title, results[0].URL)
}
