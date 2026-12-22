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

const tinyFishTestBody = `{"query":"q","page":0,"total_results":4,"results":[
	{"position":1,"site_name":"Example","title":"First &amp; best","url":"https://example.com/a","snippet":"alpha"},
	{"position":2,"title":"","url":"https://example.com/skip","snippet":"no title"},
	{"position":3,"title":"Second","url":"https://docs.example.org/b","snippet":"beta","date":"2026-11-01"},
	{"position":4,"title":"Third","url":"https://example.net/c"}
]}`

func TestParseWebSearchEngineTinyFish(t *testing.T) {
	engine, err := parseWebSearchEngine("TinyFish")
	if err != nil || engine != webSearchEngineTinyFish {
		t.Fatalf("parseWebSearchEngine(TinyFish) = %q, %v", engine, err)
	}
}

func TestRunTinyFishSearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if got := r.Header.Get("X-API-Key"); got != "test-key" {
			t.Errorf("X-API-Key = %q, want test-key", got)
		}
		if got := r.Header.Get("X-TF-Client-Name"); got != "openagent" {
			t.Errorf("X-TF-Client-Name = %q", got)
		}
		q := r.URL.Query()
		if q.Get("query") != "openagent" || q.Get("location") != "GB" || q.Get("language") != "en" {
			t.Errorf("query = %v", q)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(tinyFishTestBody))
	}))
	defer server.Close()

	params := webSearchParams{Query: "openagent", Count: 2, Language: "EN", Country: "gb"}
	results, err := runTinyFishSearch(context.Background(), params, " test-key\n", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2 (untitled result skipped, then limited)", len(results))
	}
	if results[0].Title != "First & best" || results[0].Snippet != "alpha" || results[0].SiteName != "example.com" {
		t.Errorf("results[0] = %+v", results[0])
	}
	if results[1].URL != "https://docs.example.org/b" {
		t.Errorf("results[1] = %+v", results[1])
	}
}

func TestRunTinyFishSearchCutsLongQueries(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query().Get("query")
		_, _ = w.Write([]byte(tinyFishTestBody))
	}))
	defer server.Close()

	long := strings.Repeat("é", 2500)
	if _, err := runTinyFishSearch(context.Background(), webSearchParams{Query: long, Count: 5}, "k", server.URL, server.Client()); err != nil {
		t.Fatal(err)
	}
	if got != strings.Repeat("é", 2000) {
		t.Errorf("query sent with %d runes, want 2000", len([]rune(got)))
	}
}

func TestRunTinyFishSearchRequiresKey(t *testing.T) {
	_, err := runTinyFishSearch(context.Background(), webSearchParams{Query: "q", Count: 5}, "  ", "http://127.0.0.1:1", http.DefaultClient)
	if err == nil || !strings.Contains(err.Error(), "API key") {
		t.Fatalf("err = %v, want missing key error", err)
	}
}

func TestRunTinyFishSearchRejectsMalformedKeyWithoutEcho(t *testing.T) {
	for _, key := range []string{"tf-SEC\nRETKEY", "tf-SEC\rRETKEY", "tf-SECRÉTKEY", "tf SECRETKEY"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("no request expected for key %q", key)
		}))
		_, err := runTinyFishSearch(context.Background(), webSearchParams{Query: "q", Count: 5}, key, server.URL, server.Client())
		server.Close()
		if err == nil || strings.Contains(err.Error(), "SEC") {
			t.Errorf("key %q: err = %v", key, err)
		}
	}
}

func TestRunTinyFishSearchRedactsKeyInErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"bad key ` + r.Header.Get("X-API-Key") + `"}`))
	}))
	defer server.Close()

	_, err := runTinyFishSearch(context.Background(), webSearchParams{Query: "q", Count: 5}, "tf-SECRETKEY123", server.URL, server.Client())
	if err == nil || !strings.Contains(err.Error(), "HTTP 401") || strings.Contains(err.Error(), "SECRETKEY") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunTinyFishSearchDoesNotFollowRedirects(t *testing.T) {
	var elsewhere bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			elsewhere = true
			_, _ = w.Write([]byte(tinyFishTestBody))
			return
		}
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	defer server.Close()

	_, err := runTinyFishSearch(context.Background(), webSearchParams{Query: "q", Count: 5}, "k", server.URL, server.Client())
	if err == nil || !strings.Contains(err.Error(), "HTTP 302") {
		t.Fatalf("err = %v, want HTTP 302", err)
	}
	if elsewhere {
		t.Fatal("redirect was followed")
	}
}

func TestRunTinyFishSearchNoResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"query":"q","results":[],"total_results":0,"page":0}`))
	}))
	defer server.Close()

	if _, err := runTinyFishSearch(context.Background(), webSearchParams{Query: "q", Count: 5}, "k", server.URL, server.Client()); err == nil {
		t.Fatal("expected an error when no results come back")
	}
}

// TestRunTinyFishSearchLive hits the real API. Opt in with TINYFISH_LIVE_TEST=1 and TINYFISH_API_KEY.
func TestRunTinyFishSearchLive(t *testing.T) {
	if os.Getenv("TINYFISH_LIVE_TEST") == "" {
		t.Skip("set TINYFISH_LIVE_TEST=1 and TINYFISH_API_KEY to run against api.search.tinyfish.ai")
	}
	params := webSearchParams{Query: "Go programming language", Count: 3, Language: "en", Country: "us"}
	results, err := runTinyFishSearch(context.Background(), params, os.Getenv("TINYFISH_API_KEY"), "", webSearchHTTPClient)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 {
		t.Fatal("no results")
	}
	t.Logf("%d results, first: %s %s", len(results), results[0].Title, results[0].URL)
}
