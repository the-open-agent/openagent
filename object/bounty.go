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
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/the-open-agent/openagent/util"
	"xorm.io/core"
)

const (
	BountyStateFound     = "Found"
	BountyStateSkipped   = "Skipped"
	BountyStateEvaluated = "Evaluated"
	BountyStateWorking   = "Working"
	BountyStateReady     = "Ready"
	BountyStateFailed    = "Failed"
	BountyStateSubmitted = "Submitted"
	BountyStateMerged    = "Merged"
	BountyStatePaid      = "Paid"
	BountyStateRejected  = "Rejected"
)

type Bounty struct {
	Owner       string `xorm:"varchar(100) notnull pk" json:"owner"`
	Name        string `xorm:"varchar(100) notnull pk" json:"name"`
	CreatedTime string `xorm:"varchar(100)" json:"createdTime"`
	UpdatedTime string `xorm:"varchar(100)" json:"updatedTime"`

	Source      string   `xorm:"varchar(100)" json:"source"`
	Url         string   `xorm:"varchar(500)" json:"url"`
	Repo        string   `xorm:"varchar(200)" json:"repo"`
	IssueNumber int      `json:"issueNumber"`
	Title       string   `xorm:"varchar(500)" json:"title"`
	Body        string   `xorm:"mediumtext" json:"body"`
	Labels      []string `xorm:"text" json:"labels"`
	RepoStars   int      `json:"repoStars"`
	Amount      float64  `json:"amount"`
	Currency    string   `xorm:"varchar(100)" json:"currency"`
	State       string   `xorm:"varchar(100)" json:"state"`

	AiPolicy       string  `xorm:"varchar(100)" json:"aiPolicy"`
	AiPolicyNote   string  `xorm:"varchar(1000)" json:"aiPolicyNote"`
	HasTests       bool    `json:"hasTests"`
	Attempts       int     `json:"attempts"`
	SuccessRate    float64 `json:"successRate"`
	EstimatedCost  float64 `json:"estimatedCost"`
	ExpectedValue  float64 `json:"expectedValue"`
	EvaluationText string  `xorm:"mediumtext" json:"evaluationText"`
	EvaluatedTime  string  `xorm:"varchar(100)" json:"evaluatedTime"`

	Store           string `xorm:"varchar(100)" json:"store"`
	Chat            string `xorm:"varchar(100)" json:"chat"`
	AnswerMessage   string `xorm:"varchar(100)" json:"answerMessage"`
	Workdir         string `xorm:"varchar(500)" json:"workdir"`
	Branch          string `xorm:"varchar(200)" json:"branch"`
	BaseBranch      string `xorm:"varchar(200)" json:"baseBranch"`
	WorkStartedTime string `xorm:"varchar(100)" json:"workStartedTime"`
	Instruction     string `xorm:"mediumtext" json:"instruction"`
	Summary         string `xorm:"mediumtext" json:"summary"`
	Diff            string `xorm:"mediumtext" json:"diff"`
	TestCommand     string `xorm:"varchar(500)" json:"testCommand"`
	TestOutput      string `xorm:"mediumtext" json:"testOutput"`
	TestPassed      bool   `json:"testPassed"`

	PrTitle       string `xorm:"varchar(500)" json:"prTitle"`
	PrBody        string `xorm:"mediumtext" json:"prBody"`
	PrUrl         string `xorm:"varchar(500)" json:"prUrl"`
	SubmittedTime string `xorm:"varchar(100)" json:"submittedTime"`
	MergedTime    string `xorm:"varchar(100)" json:"mergedTime"`
	PaidTime      string `xorm:"varchar(100)" json:"paidTime"`

	Income         float64 `json:"income"`
	Cost           float64 `json:"cost"`
	EvaluationCost float64 `json:"evaluationCost"`
	CostCurrency   string  `xorm:"varchar(100)" json:"costCurrency"`
	IsPublic       bool    `json:"isPublic"`
	Note           string  `xorm:"mediumtext" json:"note"`
	ErrorText      string  `xorm:"mediumtext" json:"errorText"`
}

func (b *Bounty) GetId() string {
	return fmt.Sprintf("%s/%s", b.Owner, b.Name)
}

func GetBountyName(repo string, issueNumber int) string {
	name := strings.ToLower(strings.ReplaceAll(repo, "/", "_"))
	name = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			return r
		}
		return '-'
	}, name)
	suffix := fmt.Sprintf("_%d", issueNumber)
	if len(name)+len(suffix) > 100 {
		name = name[:100-len(suffix)]
	}
	return name + suffix
}

func GetBounties(owner string) ([]*Bounty, error) {
	bounties := []*Bounty{}
	err := adapter.engine.Desc("created_time").Find(&bounties, &Bounty{Owner: owner})
	if err != nil {
		return bounties, err
	}
	return bounties, nil
}

func getBountiesByState(states ...string) ([]*Bounty, error) {
	bounties := []*Bounty{}
	err := adapter.engine.In("state", states).Desc("created_time").Find(&bounties)
	if err != nil {
		return bounties, err
	}
	return bounties, nil
}

func getBounty(owner string, name string) (*Bounty, error) {
	bounty := Bounty{Owner: owner, Name: name}
	existed, err := adapter.engine.Get(&bounty)
	if err != nil {
		return &bounty, err
	}

	if existed {
		return &bounty, nil
	}
	return nil, nil
}

func GetBounty(id string) (*Bounty, error) {
	owner, name, err := util.GetOwnerAndNameFromIdWithError(id)
	if err != nil {
		return nil, err
	}
	return getBounty(owner, name)
}

func UpdateBounty(id string, bounty *Bounty) (bool, error) {
	owner, name, err := util.GetOwnerAndNameFromIdWithError(id)
	if err != nil {
		return false, err
	}
	bountyDb, err := getBounty(owner, name)
	if err != nil {
		return false, err
	}
	if bountyDb == nil || bounty == nil {
		return false, nil
	}

	bounty.UpdatedTime = util.GetCurrentTime()
	_, err = adapter.engine.ID(core.PK{owner, name}).AllCols().Update(bounty)
	if err != nil {
		return false, err
	}

	return true, nil
}

// updateBountyCols writes only the given columns, so a background job does not
// overwrite what the owner edited on the page meanwhile.
func updateBountyCols(bounty *Bounty, cols ...string) error {
	bounty.UpdatedTime = util.GetCurrentTime()
	cols = append(cols, "updated_time")
	_, err := adapter.engine.ID(core.PK{bounty.Owner, bounty.Name}).Cols(cols...).Update(bounty)
	return err
}

func AddBounty(bounty *Bounty) (bool, error) {
	if bounty.CreatedTime == "" {
		bounty.CreatedTime = util.GetCurrentTime()
	}
	bounty.UpdatedTime = bounty.CreatedTime
	affected, err := adapter.engine.Insert(bounty)
	if err != nil {
		return false, err
	}

	return affected != 0, nil
}

func DeleteBounty(bounty *Bounty) (bool, error) {
	bountyDb, err := getBounty(bounty.Owner, bounty.Name)
	if err != nil {
		return false, err
	}
	if bountyDb != nil && bountyDb.State == BountyStateWorking {
		return false, fmt.Errorf("the bounty is being worked on, cancel the work first")
	}

	affected, err := adapter.engine.ID(core.PK{bounty.Owner, bounty.Name}).Delete(&Bounty{})
	if err != nil {
		return false, err
	}

	if affected != 0 && bountyDb != nil && bountyDb.Workdir != "" && strings.Contains(bountyDb.Workdir, getBountyWorkRoot()) {
		_ = os.RemoveAll(bountyDb.Workdir)
	}

	return affected != 0, nil
}

type BountyLedgerItem struct {
	Name            string  `json:"name"`
	Title           string  `json:"title"`
	Repo            string  `json:"repo"`
	Url             string  `json:"url"`
	Amount          float64 `json:"amount"`
	State           string  `json:"state"`
	Cost            float64 `json:"cost"`
	CostCurrency    string  `json:"costCurrency"`
	CostUsd         float64 `json:"costUsd"`
	Income          float64 `json:"income"`
	PrUrl           string  `json:"prUrl"`
	WorkStartedTime string  `json:"workStartedTime"`
	SubmittedTime   string  `json:"submittedTime"`
	MergedTime      string  `json:"mergedTime"`
	PaidTime        string  `json:"paidTime"`
	Note            string  `json:"note"`
}

type BountyLedgerMonth struct {
	Month   string  `json:"month"`
	Income  float64 `json:"income"`
	CostUsd float64 `json:"costUsd"`
}

type BountyLedger struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	UpdatedTime string  `json:"updatedTime"`
	CnyPerUsd   float64 `json:"cnyPerUsd"`

	Found     int `json:"found"`
	Evaluated int `json:"evaluated"`
	Skipped   int `json:"skipped"`
	Attempted int `json:"attempted"`
	Submitted int `json:"submitted"`
	Merged    int `json:"merged"`
	Paid      int `json:"paid"`
	Rejected  int `json:"rejected"`

	Income  float64 `json:"income"`
	CostUsd float64 `json:"costUsd"`
	CostCny float64 `json:"costCny"`
	Net     float64 `json:"net"`

	Months []*BountyLedgerMonth `json:"months"`
	Items  []*BountyLedgerItem  `json:"items"`
}

func toUsd(amount float64, currency string, cnyPerUsd float64) float64 {
	if strings.EqualFold(currency, "CNY") && cnyPerUsd > 0 {
		return amount / cnyPerUsd
	}
	return amount
}

func toCny(amount float64, currency string, cnyPerUsd float64) float64 {
	if strings.EqualFold(currency, "CNY") {
		return amount
	}
	return amount * cnyPerUsd
}

func getMonth(t string) string {
	if len(t) >= 7 {
		return t[:7]
	}
	return ""
}

// GetBountyLedger sums up every bounty the agent worked on, including the ones it failed,
// and lists them; the bounties it only found or skipped count but are not listed.
func GetBountyLedger(setting *BountySetting) (*BountyLedger, error) {
	bounties, err := GetBounties("admin")
	if err != nil {
		return nil, err
	}

	ledger := &BountyLedger{
		Title:       setting.LedgerTitle,
		Description: setting.LedgerDescription,
		CnyPerUsd:   setting.CnyPerUsd,
		Items:       []*BountyLedgerItem{},
	}
	months := map[string]*BountyLedgerMonth{}
	addMonth := func(month string) *BountyLedgerMonth {
		if month == "" {
			return nil
		}
		if months[month] == nil {
			months[month] = &BountyLedgerMonth{Month: month}
		}
		return months[month]
	}

	for _, bounty := range bounties {
		if bounty.UpdatedTime > ledger.UpdatedTime {
			ledger.UpdatedTime = bounty.UpdatedTime
		}

		ledger.Found++
		switch bounty.State {
		case BountyStateSkipped:
			ledger.Skipped++
		case BountyStateFound:
		default:
			ledger.Evaluated++
		}

		costUsd := toUsd(bounty.Cost, bounty.CostCurrency, setting.CnyPerUsd)
		ledger.CostUsd += costUsd
		ledger.CostCny += toCny(bounty.Cost, bounty.CostCurrency, setting.CnyPerUsd)
		ledger.Income += bounty.Income
		if month := addMonth(getMonth(bounty.WorkStartedTime)); month != nil {
			month.CostUsd += costUsd
		} else if month := addMonth(getMonth(bounty.EvaluatedTime)); month != nil {
			month.CostUsd += costUsd
		}
		if bounty.Income != 0 {
			paidTime := bounty.PaidTime
			if paidTime == "" {
				paidTime = bounty.UpdatedTime
			}
			if month := addMonth(getMonth(paidTime)); month != nil {
				month.Income += bounty.Income
			}
		}

		if bounty.WorkStartedTime == "" {
			continue
		}

		ledger.Attempted++
		if bounty.SubmittedTime != "" {
			ledger.Submitted++
		}
		if bounty.MergedTime != "" {
			ledger.Merged++
		}
		if bounty.State == BountyStatePaid {
			ledger.Paid++
		}
		if bounty.State == BountyStateRejected {
			ledger.Rejected++
		}

		if !bounty.IsPublic {
			continue
		}

		ledger.Items = append(ledger.Items, &BountyLedgerItem{
			Name:            bounty.Name,
			Title:           bounty.Title,
			Repo:            bounty.Repo,
			Url:             bounty.Url,
			Amount:          bounty.Amount,
			State:           bounty.State,
			Cost:            bounty.Cost,
			CostCurrency:    bounty.CostCurrency,
			CostUsd:         costUsd,
			Income:          bounty.Income,
			PrUrl:           bounty.PrUrl,
			WorkStartedTime: bounty.WorkStartedTime,
			SubmittedTime:   bounty.SubmittedTime,
			MergedTime:      bounty.MergedTime,
			PaidTime:        bounty.PaidTime,
			Note:            bounty.Note,
		})
	}

	ledger.Net = ledger.Income - ledger.CostUsd
	for _, month := range months {
		ledger.Months = append(ledger.Months, month)
	}
	sort.Slice(ledger.Months, func(i, j int) bool { return ledger.Months[i].Month < ledger.Months[j].Month })
	sort.Slice(ledger.Items, func(i, j int) bool { return ledger.Items[i].WorkStartedTime > ledger.Items[j].WorkStartedTime })
	return ledger, nil
}

// getMonthBountyCost is what this month's evaluations and work have cost, in the setting's
// cost currency, for the monthly budget.
func getMonthBountyCost(setting *BountySetting) (float64, error) {
	bounties, err := GetBounties("admin")
	if err != nil {
		return 0, err
	}

	month := getMonth(util.GetCurrentTime())
	total := 0.0
	for _, bounty := range bounties {
		if getMonth(bounty.WorkStartedTime) != month && getMonth(bounty.EvaluatedTime) != month {
			continue
		}
		if strings.EqualFold(setting.CostCurrency, "CNY") {
			total += toCny(bounty.Cost, bounty.CostCurrency, setting.CnyPerUsd)
		} else {
			total += toUsd(bounty.Cost, bounty.CostCurrency, setting.CnyPerUsd)
		}
	}
	return total, nil
}
