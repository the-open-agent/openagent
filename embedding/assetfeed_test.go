package embedding

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAssetFeedQueryVector(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Model != "assetfeed/assetfeed-embed-v1" || len(req.Input) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[0.5,-0.25]}],"usage":{"total_tokens":3}}`))
	}))
	defer srv.Close()

	p, _ := NewAssetFeedEmbeddingProvider("assetfeed/assetfeed-embed-v1", "test-key")
	p.url = srv.URL
	vec, res, err := p.QueryVector("hello", context.Background(), "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(vec) != 2 || vec[0] != 0.5 || res.TokenCount != 3 {
		t.Fatalf("unexpected result: %v %+v", vec, res)
	}

	bad, _ := NewAssetFeedEmbeddingProvider("assetfeed/assetfeed-embed-v1", "wrong")
	bad.url = srv.URL
	if _, _, err := bad.QueryVector("hello", context.Background(), "en"); err == nil {
		t.Fatal("expected error for a rejected key")
	}
}
