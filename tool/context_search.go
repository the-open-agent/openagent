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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type contextSearchResponse struct {
	Partial bool `json:"partial"`
	Results []struct {
		Title       string `json:"title"`
		URL         string `json:"url"`
		Description string `json:"description"`
		Highlights  struct {
			Code       string   `json:"code"`
			Highlights []string `json:"highlights"`
		} `json:"highlights"`
	} `json:"results"`
}

func runContextSearch(ctx context.Context, params webSearchParams, apiKey string, endpoint string, httpClient *http.Client) ([]webSearchResult, bool, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, false, fmt.Errorf("Context search requires an API key in clientSecret")
	}

	requestBytes, err := json.Marshal(map[string]interface{}{
		"query":             params.Query,
		"numResults":        params.Count,
		"country":           params.Country,
		"languages":         []string{params.Language},
		"highlightsOptions": map[string]bool{"enabled": true},
	})
	if err != nil {
		return nil, false, fmt.Errorf("could not encode Context search request")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, resolveWebSearchEndpoint(endpoint, "https://api.context.dev/v1/web/search"), bytes.NewReader(requestBytes))
	if err != nil {
		return nil, false, fmt.Errorf("invalid Context search endpoint")
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("Context search request failed")
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, false, fmt.Errorf("Context search returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, webSearchMaxResponseSize+1))
	if err != nil {
		return nil, false, fmt.Errorf("could not read Context search response")
	}
	if len(body) > webSearchMaxResponseSize {
		return nil, false, fmt.Errorf("Context search response exceeds %d bytes", webSearchMaxResponseSize)
	}
	var response contextSearchResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, false, fmt.Errorf("invalid Context search response")
	}

	results := make([]webSearchResult, 0, len(response.Results))
	for _, item := range response.Results {
		title := cleanWebSearchText(item.Title)
		resultURL := strings.TrimSpace(item.URL)
		if title == "" || resultURL == "" {
			continue
		}
		snippet := cleanWebSearchText(item.Description)
		if item.Highlights.Code == "SUCCESS" {
			if passages := cleanWebSearchText(strings.Join(item.Highlights.Highlights, "\n")); passages != "" {
				snippet = passages
			}
		}
		results = append(results, webSearchResult{
			Title:    title,
			URL:      resultURL,
			Snippet:  snippet,
			SiteName: resolveWebSearchSiteName(resultURL),
		})
	}
	if len(results) == 0 {
		return nil, false, fmt.Errorf("Context returned no search results")
	}
	return limitWebSearchResults(results, params.Count), response.Partial, nil
}
