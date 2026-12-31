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

package object

import "testing"

func TestAIAPINetworkKeepsOnlyItsOwnKey(t *testing.T) {
	const aiapi = "AI API (aiapi.network)"
	for _, tc := range []struct {
		name, savedType, newType, secret, wantSaved, wantListed string
	}{
		{"switched to AI API", "OpenAI", aiapi, "***", "", ""},
		{"switched with a new key", "OpenAI", aiapi, "new-key", "new-key", "new-key"},
		{"AI API edited", aiapi, aiapi, "***", "saved-key", "saved-key"},
		{"AI API without a key", aiapi, aiapi, "", "", ""},
		{"other types unchanged", "OpenAI", "DeepSeek", "***", "saved-key", "saved-key"},
		{"other types without a key unchanged", "DeepSeek", "DeepSeek", "", "", "external-key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saved := &Provider{Category: "Model", Type: tc.savedType, ClientSecret: "saved-key", ExternalApiKey: "external-key"}
			provider := &Provider{Category: "Model", Type: tc.newType, ClientSecret: tc.secret, ExternalApiKey: "***"}
			provider.processProviderParams(saved)
			if provider.ClientSecret != tc.wantSaved {
				t.Errorf("saved key = %q, want %q", provider.ClientSecret, tc.wantSaved)
			}
			if got := provider.GetListModelsSecret(); got != tc.wantListed {
				t.Errorf("key for listing models = %q, want %q", got, tc.wantListed)
			}
		})
	}
}
