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

package controllers

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/the-open-agent/openagent/conf"
	"github.com/the-open-agent/openagent/object"
	pipepkg "github.com/the-open-agent/openagent/pipe"
	"github.com/the-open-agent/openagent/util"
)

var (
	githubIssueUrlRegex = regexp.MustCompile(`^https://github\.com/([^/\s]+/[^/\s]+)/issues/(\d+)`)
	bountyCancelReasons sync.Map
)

// GetBounties
// @Title GetBounties
// @Tag Bounty API
// @Description get bounties
// @Success 200 {array} object.Bounty The Response object
// @router /get-bounties [get]
func (c *ApiController) GetBounties() {
	if !c.RequireGlobalAdmin() {
		return
	}

	bounties, err := object.GetBounties("admin")
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	c.ResponseOk(bounties)
}

// GetBounty
// @Title GetBounty
// @Tag Bounty API
// @Description get bounty
// @Param id query string true "The id of the bounty"
// @Success 200 {object} object.Bounty The Response object
// @router /get-bounty [get]
func (c *ApiController) GetBounty() {
	if !c.RequireGlobalAdmin() {
		return
	}

	bounty, err := object.GetBounty(c.Input().Get("id"))
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	c.ResponseOk(bounty)
}

// UpdateBounty
// @Title UpdateBounty
// @Tag Bounty API
// @Description update bounty, the work results stay as the server recorded them
// @Param id query string true "The id of the bounty"
// @Param body body object.Bounty true "The details of the bounty"
// @Success 200 {object} controllers.Response The Response object
// @router /update-bounty [post]
func (c *ApiController) UpdateBounty() {
	if !c.RequireGlobalAdmin() {
		return
	}

	id := c.Input().Get("id")
	var bounty object.Bounty
	err := json.Unmarshal(c.Ctx.Input.RequestBody, &bounty)
	if err != nil {
		c.ResponseError(err.Error())
		return
	}

	bountyDb, err := object.GetBounty(id)
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	if bountyDb == nil {
		c.ResponseError(fmt.Sprintf("the bounty: %s is not found", id))
		return
	}
	if bountyDb.State == object.BountyStateWorking {
		c.ResponseError("the agent is working on this bounty, wait until it finishes or cancel it")
		return
	}

	bounty.Owner = bountyDb.Owner
	bounty.Name = bountyDb.Name
	bounty.CreatedTime = bountyDb.CreatedTime
	bounty.Workdir = bountyDb.Workdir
	bounty.Branch = bountyDb.Branch
	bounty.Chat = bountyDb.Chat
	bounty.AnswerMessage = bountyDb.AnswerMessage
	bounty.Diff = bountyDb.Diff
	bounty.TestOutput = bountyDb.TestOutput
	bounty.TestPassed = bountyDb.TestPassed
	bounty.Cost = bountyDb.Cost
	bounty.EvaluationCost = bountyDb.EvaluationCost
	bounty.CostCurrency = bountyDb.CostCurrency
	bounty.WorkStartedTime = bountyDb.WorkStartedTime
	bounty.SubmittedTime = bountyDb.SubmittedTime
	if bounty.State == object.BountyStateWorking {
		bounty.State = bountyDb.State
	}

	c.Data["json"] = wrapActionResponse(object.UpdateBounty(id, &bounty))
	c.ServeJSON()
}

// AddBounty
// @Title AddBounty
// @Tag Bounty API
// @Description add a bounty from a GitHub issue URL
// @Param body body object.Bounty true "The bounty, only url and amount are used"
// @Success 200 {object} controllers.Response The Response object
// @router /add-bounty [post]
func (c *ApiController) AddBounty() {
	if !c.RequireGlobalAdmin() {
		return
	}

	var request object.Bounty
	err := json.Unmarshal(c.Ctx.Input.RequestBody, &request)
	if err != nil {
		c.ResponseError(err.Error())
		return
	}

	match := githubIssueUrlRegex.FindStringSubmatch(strings.TrimSpace(request.Url))
	if match == nil {
		c.ResponseError("the URL should be a GitHub issue, like https://github.com/<owner>/<repo>/issues/<number>")
		return
	}
	number, _ := strconv.Atoi(match[2])

	setting, err := object.GetBountySetting()
	if err != nil {
		c.ResponseError(err.Error())
		return
	}

	bounty := &object.Bounty{
		Owner:       "admin",
		Name:        object.GetBountyName(match[1], number),
		CreatedTime: util.GetCurrentTime(),
		Source:      "GitHub",
		Url:         fmt.Sprintf("https://github.com/%s/issues/%d", match[1], number),
		Repo:        match[1],
		IssueNumber: number,
		Title:       request.Title,
		Amount:      request.Amount,
		Currency:    "USD",
		State:       object.BountyStateFound,
		Store:       setting.Store,
		IsPublic:    true,
	}
	existing, err := object.GetBounty(bounty.GetId())
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	if existing != nil {
		c.ResponseError(fmt.Sprintf("the bounty already exists: %s", existing.Name))
		return
	}

	_, err = object.AddBounty(bounty)
	if err != nil {
		c.ResponseError(err.Error())
		return
	}

	if setting.GithubToken != "" {
		if _, err = object.EvaluateBounty(bounty.GetId()); err != nil {
			c.ResponseOk(bounty, err.Error())
			return
		}
	}
	c.ResponseOk(bounty)
}

// DeleteBounty
// @Title DeleteBounty
// @Tag Bounty API
// @Description delete bounty and its working folder
// @Param body body object.Bounty true "The details of the bounty"
// @Success 200 {object} controllers.Response The Response object
// @router /delete-bounty [post]
func (c *ApiController) DeleteBounty() {
	if !c.RequireGlobalAdmin() {
		return
	}

	var bounty object.Bounty
	err := json.Unmarshal(c.Ctx.Input.RequestBody, &bounty)
	if err != nil {
		c.ResponseError(err.Error())
		return
	}

	c.Data["json"] = wrapActionResponse(object.DeleteBounty(&bounty))
	c.ServeJSON()
}

// ScanBounties
// @Title ScanBounties
// @Tag Bounty API
// @Description search GitHub for new bounties now
// @Success 200 {object} controllers.Response The Response object
// @router /scan-bounties [post]
func (c *ApiController) ScanBounties() {
	if !c.RequireGlobalAdmin() {
		return
	}

	result, err := object.ScanBounties()
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	c.ResponseOk(result)
}

// EvaluateBounty
// @Title EvaluateBounty
// @Tag Bounty API
// @Description evaluate a bounty again
// @Param id query string true "The id of the bounty"
// @Success 200 {object} controllers.Response The Response object
// @router /evaluate-bounty [post]
func (c *ApiController) EvaluateBounty() {
	if !c.RequireGlobalAdmin() {
		return
	}

	bounty, err := object.EvaluateBounty(c.Input().Get("id"))
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	c.ResponseOk(bounty)
}

type bountyWorkRequest struct {
	Instruction string  `json:"instruction"`
	TestCommand string  `json:"testCommand"`
	PrTitle     string  `json:"prTitle"`
	PrBody      string  `json:"prBody"`
	PostAttempt bool    `json:"postAttempt"`
	Income      float64 `json:"income"`
}

func (c *ApiController) getBountyWorkRequest() (*bountyWorkRequest, bool) {
	request := bountyWorkRequest{}
	if len(c.Ctx.Input.RequestBody) == 0 {
		return &request, true
	}
	if err := json.Unmarshal(c.Ctx.Input.RequestBody, &request); err != nil {
		c.ResponseError(err.Error())
		return nil, false
	}
	return &request, true
}

// StartBountyWork
// @Title StartBountyWork
// @Tag Bounty API
// @Description let the agent work on the bounty, or continue with an instruction
// @Param id query string true "The id of the bounty"
// @Success 200 {object} controllers.Response The Response object
// @router /start-bounty-work [post]
func (c *ApiController) StartBountyWork() {
	if !c.RequireGlobalAdmin() {
		return
	}

	request, ok := c.getBountyWorkRequest()
	if !ok {
		return
	}

	bounty, err := startBountyWork(c.Input().Get("id"), request.Instruction, c.GetSessionUsername(), c.Ctx.Request.Host, c.GetAcceptLanguage())
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	c.ResponseOk(bounty)
}

// CancelBountyWork
// @Title CancelBountyWork
// @Tag Bounty API
// @Description stop the agent working on the bounty
// @Param id query string true "The id of the bounty"
// @Success 200 {object} controllers.Response The Response object
// @router /cancel-bounty-work [post]
func (c *ApiController) CancelBountyWork() {
	if !c.RequireGlobalAdmin() {
		return
	}

	bounty, err := object.GetBounty(c.Input().Get("id"))
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	if bounty == nil || bounty.State != object.BountyStateWorking {
		c.ResponseError("the agent is not working on this bounty")
		return
	}

	answerId := util.GetIdFromOwnerAndName("admin", bounty.AnswerMessage)
	if !messageAnswerJobs.cancel(answerId) {
		// the job is gone, e.g. after a restart, so close the round here
		if err = object.FinishBountyWork(bounty.GetId(), "Canceled by the owner."); err != nil {
			c.ResponseError(err.Error())
			return
		}
	} else {
		bountyCancelReasons.Store(bounty.GetId(), "Canceled by the owner.")
	}
	c.ResponseOk()
}

// RunBountyTests
// @Title RunBountyTests
// @Tag Bounty API
// @Description run the bounty's test command in its folder
// @Param id query string true "The id of the bounty"
// @Success 200 {object} controllers.Response The Response object
// @router /run-bounty-tests [post]
func (c *ApiController) RunBountyTests() {
	if !c.RequireGlobalAdmin() {
		return
	}

	request, ok := c.getBountyWorkRequest()
	if !ok {
		return
	}

	bounty, err := object.GetBounty(c.Input().Get("id"))
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	if bounty == nil || bounty.Workdir == "" {
		c.ResponseError("the agent has not worked on this bounty yet")
		return
	}
	if bounty.State == object.BountyStateWorking {
		c.ResponseError("the agent is working on this bounty, wait until it finishes or cancel it")
		return
	}

	setting, err := object.GetBountySetting()
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	if request.TestCommand != "" {
		bounty.TestCommand = strings.TrimSpace(request.TestCommand)
	}
	object.RunBountyTests(bounty, setting)
	if err = object.UpdateBountyTestResult(bounty); err != nil {
		c.ResponseError(err.Error())
		return
	}
	c.ResponseOk(bounty)
}

// SubmitBounty
// @Title SubmitBounty
// @Tag Bounty API
// @Description push the change to the owner's fork and open the pull request
// @Param id query string true "The id of the bounty"
// @Success 200 {object} controllers.Response The Response object
// @router /submit-bounty [post]
func (c *ApiController) SubmitBounty() {
	if !c.RequireGlobalAdmin() {
		return
	}

	request, ok := c.getBountyWorkRequest()
	if !ok {
		return
	}

	bounty, err := object.SubmitBounty(c.Input().Get("id"), request.PrTitle, request.PrBody, request.PostAttempt)
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	c.ResponseOk(bounty)
}

// MarkBountyPaid
// @Title MarkBountyPaid
// @Tag Bounty API
// @Description record the money received for a bounty
// @Param id query string true "The id of the bounty"
// @Success 200 {object} controllers.Response The Response object
// @router /mark-bounty-paid [post]
func (c *ApiController) MarkBountyPaid() {
	if !c.RequireGlobalAdmin() {
		return
	}

	request, ok := c.getBountyWorkRequest()
	if !ok {
		return
	}

	bounty, err := object.GetBounty(c.Input().Get("id"))
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	if bounty == nil {
		c.ResponseError("the bounty is not found")
		return
	}
	if request.Income <= 0 {
		c.ResponseError("the income should be more than 0")
		return
	}

	bounty.Income = request.Income
	bounty.PaidTime = util.GetCurrentTime()
	bounty.State = object.BountyStatePaid
	c.Data["json"] = wrapActionResponse(object.UpdateBounty(bounty.GetId(), bounty))
	c.ServeJSON()
}

// GetBountySetting
// @Title GetBountySetting
// @Tag Bounty API
// @Description get the bounty settings
// @Success 200 {object} object.BountySetting The Response object
// @router /get-bounty-setting [get]
func (c *ApiController) GetBountySetting() {
	if !c.RequireGlobalAdmin() {
		return
	}

	setting, err := object.GetBountySetting()
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	c.ResponseOk(object.GetMaskedBountySetting(setting))
}

// UpdateBountySetting
// @Title UpdateBountySetting
// @Tag Bounty API
// @Description update the bounty settings
// @Param body body object.BountySetting true "The bounty settings"
// @Success 200 {object} controllers.Response The Response object
// @router /update-bounty-setting [post]
func (c *ApiController) UpdateBountySetting() {
	if !c.RequireGlobalAdmin() {
		return
	}

	var setting object.BountySetting
	err := json.Unmarshal(c.Ctx.Input.RequestBody, &setting)
	if err != nil {
		c.ResponseError(err.Error())
		return
	}

	c.Data["json"] = wrapActionResponse(object.UpdateBountySetting(&setting))
	c.ServeJSON()
}

// GetBountyLedger
// @Title GetBountyLedger
// @Tag Bounty API
// @Description get the public ledger of the bounties the agent worked on
// @Success 200 {object} object.BountyLedger The Response object
// @router /get-bounty-ledger [get]
func (c *ApiController) GetBountyLedger() {
	setting, err := object.GetBountySetting()
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	if !setting.IsLedgerPublic && !c.IsGlobalAdmin() {
		c.ResponseError("the bounty ledger is not public")
		return
	}

	ledger, err := object.GetBountyLedger(setting)
	if err != nil {
		c.ResponseError(err.Error())
		return
	}
	c.ResponseOk(ledger)
}

func startBountyWork(id string, instruction string, username string, host string, lang string) (*object.Bounty, error) {
	bounty, err := object.GetBounty(id)
	if err != nil {
		return nil, err
	}
	if bounty == nil {
		return nil, fmt.Errorf("the bounty: %s is not found", id)
	}

	switch bounty.State {
	case object.BountyStateFound, object.BountyStateEvaluated, object.BountyStateSkipped, object.BountyStateReady, object.BountyStateFailed:
	default:
		return nil, fmt.Errorf("the agent cannot work on a bounty in the %s state", bounty.State)
	}
	if bounty.AiPolicy == "Forbidden" {
		return nil, fmt.Errorf("the repository does not accept AI contributions")
	}

	setting, err := object.GetBountySetting()
	if err != nil {
		return nil, err
	}
	working, err := object.GetBounties("admin")
	if err != nil {
		return nil, err
	}
	for _, other := range working {
		if other.State == object.BountyStateWorking {
			return nil, fmt.Errorf("the agent is already working on %s, one bounty at a time", other.Name)
		}
	}
	if setting.MonthlyBudget > 0 {
		monthCost, err := object.GetMonthBountyCost(setting)
		if err != nil {
			return nil, err
		}
		if monthCost >= setting.MonthlyBudget {
			return nil, fmt.Errorf("this month's bounty budget is used up: %.2f of %.2f %s", monthCost, setting.MonthlyBudget, setting.CostCurrency)
		}
	}

	storeName := bounty.Store
	if storeName == "" {
		storeName = setting.Store
	}
	var store *object.Store
	if storeName != "" {
		store, err = object.GetStore(util.GetIdFromOwnerAndName("admin", storeName))
	} else {
		store, err = object.GetDefaultStore("admin")
	}
	if err != nil {
		return nil, err
	}
	if store == nil {
		return nil, fmt.Errorf("choose the agent that works on bounties in the bounty settings")
	}
	if !object.StoreHasShellTool(store) {
		return nil, fmt.Errorf("the agent %s has no shell tool, add one so it can change and test the code", store.Name)
	}

	if err = object.PrepareBountyWorkdir(bounty); err != nil {
		return nil, err
	}

	bounty.Store = store.Name
	bounty.Instruction = strings.TrimSpace(instruction)
	if bounty.CostCurrency == "" {
		bounty.CostCurrency = setting.CostCurrency
	}
	question, err := object.GetBountyWorkPrompt(bounty)
	if err != nil {
		return nil, err
	}

	chat, err := ensureBountyChat(bounty, store, username)
	if err != nil {
		return nil, err
	}
	_, answerMessage, err := addPipeQuestionAndAnswerMessages(chat, &pipepkg.IncomingMessage{Username: username, Text: question})
	if err != nil {
		return nil, err
	}

	bounty.Chat = chat.Name
	bounty.AnswerMessage = answerMessage.Name
	bounty.State = object.BountyStateWorking
	bounty.ErrorText = ""
	if bounty.WorkStartedTime == "" {
		bounty.WorkStartedTime = util.GetCurrentTime()
	}
	if err = object.UpdateBountyWorkStart(bounty); err != nil {
		return nil, err
	}

	answerId := answerMessage.GetId()
	job := messageAnswerJobs.getOrStart(answerId, host, lang, true, true)
	go watchBountyWork(bounty.GetId(), chat.GetId(), answerId, job, setting)
	return bounty, nil
}

func ensureBountyChat(bounty *object.Bounty, store *object.Store, username string) (*object.Chat, error) {
	if bounty.Chat != "" {
		chat, err := object.GetChat(util.GetIdFromOwnerAndName("admin", bounty.Chat))
		if err != nil {
			return nil, err
		}
		if chat != nil {
			return chat, nil
		}
	}

	name := "bounty_" + bounty.Name
	if len(name) > 90 {
		name = name[:90]
	}
	// a bounty that was deleted and found again leaves its old chat behind
	existing, err := object.GetChat(util.GetIdFromOwnerAndName("admin", name))
	if err != nil {
		return nil, err
	}
	if existing != nil {
		name = fmt.Sprintf("%s_%s", name, util.GetRandomName())
	}
	currentTime := util.GetCurrentTime()
	chat := &object.Chat{
		Owner:        "admin",
		Name:         name,
		CreatedTime:  currentTime,
		UpdatedTime:  currentTime,
		Organization: conf.GetConfigString("casdoorOrganization"),
		DisplayName:  fmt.Sprintf("Bounty: %s #%d", bounty.Repo, bounty.IssueNumber),
		Store:        store.Name,
		Category:     "Bounty",
		User:         username,
		UserAgent:    "bounty",
	}
	if _, err := object.AddChat(chat); err != nil {
		return nil, err
	}
	return chat, nil
}

// watchBountyWork waits for the agent's answer, stops it when the bounty's cost cap is
// reached, and records the result.
func watchBountyWork(bountyId string, chatId string, answerId string, job *messageAnswerJob, setting *object.BountySetting) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_, ch, unsubscribe, finished := job.subscribe()
			if !finished {
				for range ch {
				}
			}
			unsubscribe()
			if finished || job.isDone() {
				return
			}
		}
	}()

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			reason := ""
			if value, ok := bountyCancelReasons.LoadAndDelete(bountyId); ok {
				reason = value.(string)
			}
			if err := object.FinishBountyWork(bountyId, reason); err != nil {
				fmt.Printf("bounty: finish %s: %s\n", bountyId, err.Error())
			}
			return
		case <-ticker.C:
			if setting.MaxCostPerBounty <= 0 {
				continue
			}
			bounty, err := object.GetBounty(bountyId)
			chat, err2 := object.GetChat(chatId)
			if err != nil || err2 != nil || bounty == nil || chat == nil {
				continue
			}
			cost := bounty.EvaluationCost + object.ConvertBountyCost(bounty, setting, chat.Price, chat.Currency)
			if cost >= setting.MaxCostPerBounty {
				bountyCancelReasons.Store(bountyId, fmt.Sprintf("Stopped: the cost reached the cap of %.2f %s per bounty.", setting.MaxCostPerBounty, bounty.CostCurrency))
				messageAnswerJobs.cancel(answerId)
			}
		}
	}
}

func (j *messageAnswerJob) isDone() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.done
}
