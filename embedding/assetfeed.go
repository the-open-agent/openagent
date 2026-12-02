// Copyright 2025 The OpenAgent Authors. All Rights Reserved.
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

package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/the-open-agent/openagent/i18n"
)

const assetFeedEmbeddingUrl = "https://api.assetfeed.com/api/v1/models/embeddings"

type AssetFeedEmbeddingProvider struct {
	subType string
	apiKey  string
	url     string
}

func NewAssetFeedEmbeddingProvider(subType string, apiKey string) (*AssetFeedEmbeddingProvider, error) {
	p := &AssetFeedEmbeddingProvider{
		subType: subType,
		apiKey:  apiKey,
		url:     assetFeedEmbeddingUrl,
	}
	return p, nil
}

func (p *AssetFeedEmbeddingProvider) GetPricing() string {
	return `URL:
https://assetfeed.com/pricing

Embedding models are billed in credits. Free accounts get 100 credits a month.
`
}

func (p *AssetFeedEmbeddingProvider) QueryVector(text string, ctx context.Context, lang string) ([]float32, *EmbeddingResult, error) {
	if text == "" {
		return nil, nil, errors.New(i18n.Translate(lang, "embedding:text cannot be empty"))
	}

	payload := map[string]interface{}{
		"model": p.subType,
		"input": []string{text},
	}

	reqBody, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, fmt.Errorf(i18n.Translate(lang, "embedding:failed to marshal payload: %v"), err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", p.url, bytes.NewReader(reqBody))
	if err != nil {
		return nil, nil, fmt.Errorf(i18n.Translate(lang, "embedding:failed to create request: %v"), err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf(i18n.Translate(lang, "embedding:failed to get valid response, status code: %d"), resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, fmt.Errorf(i18n.Translate(lang, "embedding:failed to read response body: %v"), err)
	}

	var apiResponse struct {
		Usage struct {
			TotalTokens int `json:"total_tokens"`
		} `json:"usage"`
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &apiResponse); err != nil {
		return nil, nil, fmt.Errorf(i18n.Translate(lang, "embedding:failed to unmarshal response: %v"), err)
	}

	if len(apiResponse.Data) == 0 {
		return nil, nil, errors.New(i18n.Translate(lang, "embedding:no embeddings found in the response"))
	}

	// Billed in credits, not currency, so no per-token price is reported.
	embeddingResult := &EmbeddingResult{TokenCount: apiResponse.Usage.TotalTokens}
	return apiResponse.Data[0].Embedding, embeddingResult, nil
}
