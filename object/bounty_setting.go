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

import (
	"path/filepath"
	"strings"

	"github.com/the-open-agent/openagent/conf"
	"github.com/the-open-agent/openagent/util"
	"xorm.io/core"
)

const DefaultBountyQuery = "commenter:app/algora-pbc is:issue is:open"

type BountySetting struct {
	Owner       string `xorm:"varchar(100) notnull pk" json:"owner"`
	Name        string `xorm:"varchar(100) notnull pk" json:"name"`
	CreatedTime string `xorm:"varchar(100)" json:"createdTime"`

	IsEnabled     bool   `json:"isEnabled"`
	GithubToken   string `xorm:"varchar(500)" json:"githubToken"`
	GithubUser    string `xorm:"varchar(100)" json:"githubUser"`
	Store         string `xorm:"varchar(100)" json:"store"`
	ModelProvider string `xorm:"varchar(100)" json:"modelProvider"`
	Lang          string `xorm:"varchar(100)" json:"lang"`

	Queries            []string `xorm:"text" json:"queries"`
	ExcludedRepos      []string `xorm:"text" json:"excludedRepos"`
	MinAmount          float64  `json:"minAmount"`
	MinStars           int      `json:"minStars"`
	MaxAttempts        int      `json:"maxAttempts"`
	RadarIntervalHours int      `json:"radarIntervalHours"`
	AutoEvaluate       bool     `json:"autoEvaluate"`

	CostCurrency     string  `xorm:"varchar(100)" json:"costCurrency"`
	CnyPerUsd        float64 `json:"cnyPerUsd"`
	MonthlyBudget    float64 `json:"monthlyBudget"`
	MaxCostPerBounty float64 `json:"maxCostPerBounty"`
	TestTimeout      int     `json:"testTimeout"`

	IsLedgerPublic    bool   `json:"isLedgerPublic"`
	LedgerTitle       string `xorm:"varchar(200)" json:"ledgerTitle"`
	LedgerDescription string `xorm:"mediumtext" json:"ledgerDescription"`

	LastScanTime   string `xorm:"varchar(100)" json:"lastScanTime"`
	LastScanResult string `xorm:"varchar(1000)" json:"lastScanResult"`
}

func newBountySetting() *BountySetting {
	return &BountySetting{
		Owner:              "admin",
		Name:               "default",
		CreatedTime:        util.GetCurrentTime(),
		Lang:               "en",
		Queries:            []string{DefaultBountyQuery},
		ExcludedRepos:      []string{},
		MinAmount:          50,
		MinStars:           100,
		MaxAttempts:        3,
		RadarIntervalHours: 6,
		AutoEvaluate:       true,
		CostCurrency:       "CNY",
		CnyPerUsd:          7.2,
		MonthlyBudget:      300,
		MaxCostPerBounty:   30,
		TestTimeout:        20,
		LedgerTitle:        "OpenAgent Bounty Ledger",
	}
}

func GetBountySetting() (*BountySetting, error) {
	setting := BountySetting{Owner: "admin", Name: "default"}
	existed, err := adapter.engine.Get(&setting)
	if err != nil {
		return nil, err
	}
	if existed {
		setting.fillDefaults()
		return &setting, nil
	}

	newSetting := newBountySetting()
	_, err = adapter.engine.Insert(newSetting)
	if err != nil {
		return nil, err
	}
	return newSetting, nil
}

func (s *BountySetting) fillDefaults() {
	if s.CnyPerUsd <= 0 {
		s.CnyPerUsd = 7.2
	}
	if s.CostCurrency == "" {
		s.CostCurrency = "CNY"
	}
	if s.TestTimeout <= 0 {
		s.TestTimeout = 20
	}
	if s.Lang == "" {
		s.Lang = "en"
	}
}

func GetMaskedBountySetting(setting *BountySetting) *BountySetting {
	if setting != nil && setting.GithubToken != "" {
		setting.GithubToken = "***"
	}
	return setting
}

func UpdateBountySetting(setting *BountySetting) (bool, error) {
	settingDb, err := GetBountySetting()
	if err != nil {
		return false, err
	}

	setting.Owner = "admin"
	setting.Name = "default"
	setting.CreatedTime = settingDb.CreatedTime
	setting.LastScanTime = settingDb.LastScanTime
	setting.LastScanResult = settingDb.LastScanResult
	if setting.GithubToken == "***" {
		setting.GithubToken = settingDb.GithubToken
	}
	setting.GithubToken = strings.TrimSpace(setting.GithubToken)
	if setting.GithubToken != settingDb.GithubToken {
		setting.GithubUser = ""
		if setting.GithubToken != "" {
			user, err := getGithubLogin(setting.GithubToken)
			if err != nil {
				return false, err
			}
			setting.GithubUser = user
		}
	}

	_, err = adapter.engine.ID(core.PK{"admin", "default"}).AllCols().Update(setting)
	if err != nil {
		return false, err
	}
	return true, nil
}

func updateBountySettingScan(result string) {
	setting := &BountySetting{LastScanTime: util.GetCurrentTime(), LastScanResult: result}
	_, _ = adapter.engine.ID(core.PK{"admin", "default"}).Cols("last_scan_time", "last_scan_result").Update(setting)
}

func getBountyWorkRoot() string {
	root := conf.GetConfigString("bountyWorkDir")
	if root == "" {
		root = "bounties"
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return root
	}
	return abs
}
