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
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/the-open-agent/openagent/model"
	"github.com/the-open-agent/openagent/util"
)

var (
	bountyLabelAmountRegex   = regexp.MustCompile(`^\$\s*([0-9][0-9,]*(?:\.[0-9]+)?)\s*([kK])?$`)
	bountyCommentAmountRegex = regexp.MustCompile(`💎\s*\$\s*([0-9][0-9,]*(?:\.[0-9]+)?)\s*([kK])?\s*bounty`)
	bountyTitleAmountRegex   = regexp.MustCompile(`(?i)bounty[^$\n]{0,10}\$\s*([0-9][0-9,]*(?:\.[0-9]+)?)\s*([kK])?|\$\s*([0-9][0-9,]*(?:\.[0-9]+)?)\s*([kK])?\s*bounty`)

	bountyAiForbiddenRegexes = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(no|not|don'?t|do not|never|won'?t|will not|cannot|can'?t|prohibit\w*|ban\w*|forbid\w*|reject\w*|disallow\w*)\b[^.\n]{0,80}\b(ai|llms?|chatgpt|copilot|claude|gpt|machine[- ]generated|ai[- ]generated|generative|ai[- ]assisted|coding agents?)\b`),
		regexp.MustCompile(`(?i)\b(ai|llm)[- ](generated|assisted|written)\b[^.\n]{0,80}\b(not|no|prohibit\w*|ban\w*|reject\w*|close\w*|disallow\w*)\b`),
	}
	bountyAiAllowedRegexes = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(ai|llms?|coding agents?|copilot)\b[^.\n]{0,60}\b(allowed|welcome|permitted|accepted|fine|ok)\b`),
	}

	bountyScanLock sync.Mutex
)

func parseBountyAmount(value string, kilo string) float64 {
	amount, err := strconv.ParseFloat(strings.ReplaceAll(value, ",", ""), 64)
	if err != nil {
		return 0
	}
	if kilo != "" {
		amount *= 1000
	}
	return amount
}

func getBountyAmountFromLabels(labels []*githubLabel) float64 {
	amount := 0.0
	for _, label := range labels {
		match := bountyLabelAmountRegex.FindStringSubmatch(strings.TrimSpace(label.Name))
		if match != nil {
			amount = math.Max(amount, parseBountyAmount(match[1], match[2]))
		}
	}
	return amount
}

func getBountyAmountFromComments(comments []*githubComment) float64 {
	amount := 0.0
	for _, comment := range comments {
		for _, match := range bountyCommentAmountRegex.FindAllStringSubmatch(comment.Body, -1) {
			amount = math.Max(amount, parseBountyAmount(match[1], match[2]))
		}
	}
	return amount
}

func getBountyAmountFromTitle(title string) float64 {
	match := bountyTitleAmountRegex.FindStringSubmatch(title)
	if match == nil {
		return 0
	}
	if match[1] != "" {
		return parseBountyAmount(match[1], match[2])
	}
	return parseBountyAmount(match[3], match[4])
}

func hasAlgoraComment(comments []*githubComment) bool {
	for _, comment := range comments {
		if comment.User != nil && strings.HasPrefix(comment.User.Login, "algora-pbc") {
			return true
		}
	}
	return false
}

func hasAlgoraLabel(labels []*githubLabel) bool {
	for _, label := range labels {
		if strings.Contains(label.Name, "💎") {
			return true
		}
	}
	return false
}

func getLabelNames(labels []*githubLabel) []string {
	names := []string{}
	for _, label := range labels {
		names = append(names, label.Name)
	}
	return names
}

func isBountyRepoExcluded(setting *BountySetting, repo string) bool {
	repo = strings.ToLower(repo)
	owner := strings.SplitN(repo, "/", 2)[0]
	for _, excluded := range setting.ExcludedRepos {
		excluded = strings.ToLower(strings.TrimSpace(excluded))
		if excluded == "" {
			continue
		}
		if excluded == repo || excluded == owner || excluded == owner+"/*" {
			return true
		}
	}
	return false
}

func truncateBountyText(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "\n..."
}

// ScanBounties searches GitHub with every query in the setting and adds the open bounties
// that are new, large enough and in a repo with enough stars.
func ScanBounties() (string, error) {
	if !bountyScanLock.TryLock() {
		return "", fmt.Errorf("a scan is already running")
	}
	defer bountyScanLock.Unlock()

	setting, err := GetBountySetting()
	if err != nil {
		return "", err
	}
	if setting.GithubToken == "" {
		return "", fmt.Errorf("the GitHub token is not set in the bounty settings")
	}

	bounties, err := GetBounties("admin")
	if err != nil {
		return "", err
	}
	known := map[string]bool{}
	for _, bounty := range bounties {
		known[bounty.Name] = true
	}

	repos := map[string]*githubRepo{}
	added := []*Bounty{}
	seen := 0
	for _, query := range setting.Queries {
		query = strings.TrimSpace(query)
		if query == "" {
			continue
		}

		issues, err := searchGithubIssues(setting.GithubToken, query, 50)
		if err != nil {
			updateBountySettingScan(err.Error())
			return "", err
		}

		for _, issue := range issues {
			if issue.PullRequest != nil || issue.State != "open" {
				continue
			}
			repoName := strings.TrimPrefix(issue.RepositoryUrl, getGithubApiUrl()+"/repos/")
			repoName = strings.TrimPrefix(repoName, "https://api.github.com/repos/")
			name := GetBountyName(repoName, issue.Number)
			if known[name] {
				continue
			}
			known[name] = true
			seen++

			if isBountyRepoExcluded(setting, repoName) {
				continue
			}

			amount := getBountyAmountFromLabels(issue.Labels)
			source := "GitHub"
			if hasAlgoraLabel(issue.Labels) {
				source = "Algora"
			}
			if amount == 0 || source == "GitHub" {
				comments, err := getGithubIssueComments(setting.GithubToken, repoName, issue.Number)
				if err == nil {
					if hasAlgoraComment(comments) {
						source = "Algora"
					}
					amount = math.Max(amount, getBountyAmountFromComments(comments))
				}
			}
			if amount == 0 {
				amount = getBountyAmountFromTitle(issue.Title)
			}
			if amount == 0 || amount < setting.MinAmount {
				continue
			}

			repo, ok := repos[repoName]
			if !ok {
				repo, err = getGithubRepo(setting.GithubToken, repoName)
				if err != nil {
					repo = nil
				}
				repos[repoName] = repo
			}
			if repo == nil || repo.Archived || repo.StargazersCount < setting.MinStars {
				continue
			}

			bounty := &Bounty{
				Owner:       "admin",
				Name:        name,
				CreatedTime: util.GetCurrentTime(),
				Source:      source,
				Url:         issue.HtmlUrl,
				Repo:        repoName,
				IssueNumber: issue.Number,
				Title:       issue.Title,
				Body:        truncateBountyText(issue.Body, 20000),
				Labels:      getLabelNames(issue.Labels),
				RepoStars:   repo.StargazersCount,
				Amount:      amount,
				Currency:    "USD",
				State:       BountyStateFound,
				Store:       setting.Store,
				BaseBranch:  repo.DefaultBranch,
				IsPublic:    true,
			}
			if _, err = AddBounty(bounty); err != nil {
				return "", err
			}
			added = append(added, bounty)
		}
	}

	result := fmt.Sprintf("checked %d new issues, added %d bounties", seen, len(added))
	if setting.AutoEvaluate {
		evaluated := 0
		for _, bounty := range added {
			if _, err := EvaluateBounty(bounty.GetId()); err != nil {
				fmt.Printf("bounty: evaluate %s: %s\n", bounty.Name, err.Error())
				continue
			}
			evaluated++
		}
		result += fmt.Sprintf(", evaluated %d", evaluated)
	}

	updateBountySettingScan(result)
	return result, nil
}

func detectBountyAiPolicy(files map[string]string) (string, string) {
	for _, path := range []string{"AGENTS.md", "CONTRIBUTING.md", ".github/CONTRIBUTING.md", "docs/CONTRIBUTING.md", ".github/pull_request_template.md", "CODE_OF_CONDUCT.md"} {
		text := files[path]
		if text == "" {
			continue
		}
		for _, regex := range bountyAiForbiddenRegexes {
			if match := regex.FindString(text); match != "" {
				return "Forbidden", fmt.Sprintf("%s: \"%s\"", path, strings.TrimSpace(match))
			}
		}
	}
	for path, text := range files {
		for _, regex := range bountyAiAllowedRegexes {
			if match := regex.FindString(text); match != "" {
				return "Allowed", fmt.Sprintf("%s: \"%s\"", path, strings.TrimSpace(match))
			}
		}
	}
	return "Unknown", ""
}

var bountyTestPathRegex = regexp.MustCompile(`(?i)(_test\.go$|(^|/)tests?/|(^|/)test_[^/]*\.py$|_test\.py$|\.(test|spec)\.[jt]sx?$|(^|/)__tests__/|(^|/)spec/|Test\.java$|_spec\.rb$)`)

func getBountyTestHint(paths []string) (bool, string) {
	hasTests := false
	files := map[string]bool{}
	for _, path := range paths {
		if bountyTestPathRegex.MatchString(path) {
			hasTests = true
		}
		if !strings.Contains(path, "/") {
			files[path] = true
		}
	}

	hint := ""
	switch {
	case files["go.mod"]:
		hint = "go test ./..."
	case files["Cargo.toml"]:
		hint = "cargo test"
	case files["package.json"]:
		hint = "npm test"
	case files["pyproject.toml"] || files["setup.py"] || files["pytest.ini"]:
		hint = "pytest"
	case files["pom.xml"]:
		hint = "mvn test"
	case files["build.gradle"] || files["build.gradle.kts"]:
		hint = "./gradlew test"
	case files["Gemfile"]:
		hint = "bundle exec rake test"
	}
	return hasTests, hint
}

func getBountyModelProvider(setting *BountySetting) (model.ModelProvider, error) {
	var provider *Provider
	var err error
	if setting.ModelProvider != "" {
		provider, err = GetProviderByOwnerAndName("admin", setting.ModelProvider)
	} else {
		provider, err = GetDefaultModelProvider()
	}
	if err != nil {
		return nil, err
	}
	if provider == nil {
		return nil, nil
	}
	return provider.GetModelProvider(setting.Lang)
}

func addBountyCost(bounty *Bounty, setting *BountySetting, price float64, currency string) {
	if price == 0 {
		return
	}
	if bounty.CostCurrency == "" {
		bounty.CostCurrency = setting.CostCurrency
	}
	cost := toUsd(price, currency, setting.CnyPerUsd)
	if strings.EqualFold(bounty.CostCurrency, "CNY") {
		cost = toCny(price, currency, setting.CnyPerUsd)
	}
	bounty.Cost += cost
	bounty.EvaluationCost += cost
}

func ConvertBountyCost(bounty *Bounty, setting *BountySetting, price float64, currency string) float64 {
	if strings.EqualFold(bounty.CostCurrency, "CNY") {
		return toCny(price, currency, setting.CnyPerUsd)
	}
	return toUsd(price, currency, setting.CnyPerUsd)
}

type bountyJudgement struct {
	AiPolicy     string  `json:"aiPolicy"`
	AiPolicyNote string  `json:"aiPolicyNote"`
	SuccessRate  float64 `json:"successRate"`
	TestCommand  string  `json:"testCommand"`
	Reason       string  `json:"reason"`
}

const bountyJudgeSystemPrompt = `You decide whether an AI coding agent should try a paid GitHub bounty issue.
Reply with one JSON object and nothing else:
{"aiPolicy": "Allowed" | "Forbidden" | "Unknown", "aiPolicyNote": "<the sentence from the repo that decides it, or empty>", "successRate": <0 to 1>, "testCommand": "<the command that runs the relevant tests, or empty>", "reason": "<two or three short sentences>"}
aiPolicy is Forbidden when the repository's rules reject AI-generated or AI-assisted contributions, Allowed when they explicitly accept them, otherwise Unknown.
successRate is the chance that an autonomous coding agent working alone in a clone of the repository produces a pull request the maintainers merge: lower it for vague issues, large features, design work, UI that needs screenshots or demo videos, hardware, accounts or paid services the agent cannot reach, and issues where the maintainers already picked someone.`

func judgeBounty(setting *BountySetting, bounty *Bounty, comments []*githubComment, files map[string]string, hasTests bool, testHint string) (*bountyJudgement, float64, string, error) {
	modelProvider, err := getBountyModelProvider(setting)
	if err != nil || modelProvider == nil {
		return nil, 0, "", err
	}

	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("Repository: %s (%d stars)\nIssue #%d: %s\nBounty: $%.0f\n\nIssue body:\n%s\n", bounty.Repo, bounty.RepoStars, bounty.IssueNumber, bounty.Title, bounty.Amount, truncateBountyText(bounty.Body, 6000)))
	builder.WriteString("\nComments:\n")
	for i, comment := range comments {
		if i >= 15 {
			builder.WriteString("...\n")
			break
		}
		login := ""
		if comment.User != nil {
			login = comment.User.Login
		}
		builder.WriteString(fmt.Sprintf("- %s: %s\n", login, truncateBountyText(strings.ReplaceAll(comment.Body, "\n", " "), 400)))
	}
	builder.WriteString(fmt.Sprintf("\nRepository has tests: %v; likely test command: %s\n", hasTests, testHint))
	for path, text := range files {
		builder.WriteString(fmt.Sprintf("\n%s:\n%s\n", path, truncateBountyText(text, 3000)))
	}

	var writer MyWriter
	modelResult, err := modelProvider.QueryText(builder.String(), &writer, []*model.RawMessage{}, bountyJudgeSystemPrompt, []*model.RawMessage{}, nil, setting.Lang)
	if err != nil {
		return nil, 0, "", err
	}

	price, currency := 0.0, ""
	if modelResult != nil {
		price, currency = modelResult.TotalPrice, modelResult.Currency
	}

	text := writer.String()
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, price, currency, fmt.Errorf("the model did not return JSON: %s", truncateBountyText(text, 200))
	}
	judgement := bountyJudgement{}
	if err = json.Unmarshal([]byte(text[start:end+1]), &judgement); err != nil {
		return nil, price, currency, err
	}
	judgement.SuccessRate = math.Max(0, math.Min(1, judgement.SuccessRate))
	return &judgement, price, currency, nil
}

func getBountyAttempts(setting *BountySetting, bounty *Bounty, comments []*githubComment) int {
	users := map[string]bool{}
	for _, comment := range comments {
		if comment.User == nil || strings.EqualFold(comment.User.Login, setting.GithubUser) {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(comment.Body), "/attempt") {
			users[strings.ToLower(comment.User.Login)] = true
		}
	}

	claims, err := countGithubIssues(setting.GithubToken, fmt.Sprintf(`repo:%s is:pr is:open "claim #%d"`, bounty.Repo, bounty.IssueNumber))
	if err != nil {
		claims = 0
	}
	if claims > len(users) {
		return claims
	}
	return len(users)
}

func getAverageBountyWorkCost(setting *BountySetting) float64 {
	bounties, err := GetBounties("admin")
	if err != nil {
		return 0
	}
	total, count := 0.0, 0
	for _, bounty := range bounties {
		if bounty.WorkStartedTime == "" || bounty.State == BountyStateWorking {
			continue
		}
		if strings.EqualFold(setting.CostCurrency, "CNY") {
			total += toCny(bounty.Cost, bounty.CostCurrency, setting.CnyPerUsd)
		} else {
			total += toUsd(bounty.Cost, bounty.CostCurrency, setting.CnyPerUsd)
		}
		count++
	}
	if count < 3 {
		return 0
	}
	return total / float64(count)
}

// EvaluateBounty looks at the issue, its comments and the repository's contribution rules,
// and works out whether AI contributions are allowed, how many people already try it, and
// the expected value of trying it.
func EvaluateBounty(id string) (*Bounty, error) {
	bounty, err := GetBounty(id)
	if err != nil {
		return nil, err
	}
	if bounty == nil {
		return nil, fmt.Errorf("the bounty: %s is not found", id)
	}

	setting, err := GetBountySetting()
	if err != nil {
		return nil, err
	}
	if setting.GithubToken == "" {
		return nil, fmt.Errorf("the GitHub token is not set in the bounty settings")
	}

	lines := []string{}
	issue, err := getGithubIssue(setting.GithubToken, bounty.Repo, bounty.IssueNumber)
	if err != nil {
		return nil, err
	}
	bounty.Title = issue.Title
	bounty.Body = truncateBountyText(issue.Body, 20000)
	bounty.Labels = getLabelNames(issue.Labels)
	if amount := getBountyAmountFromLabels(issue.Labels); amount > 0 {
		bounty.Amount = amount
	}

	comments, err := getGithubIssueComments(setting.GithubToken, bounty.Repo, bounty.IssueNumber)
	if err != nil {
		return nil, err
	}
	if amount := getBountyAmountFromComments(comments); amount > bounty.Amount {
		bounty.Amount = amount
	}
	bounty.Attempts = getBountyAttempts(setting, bounty, comments)

	repo, err := getGithubRepo(setting.GithubToken, bounty.Repo)
	if err != nil {
		return nil, err
	}
	bounty.RepoStars = repo.StargazersCount
	bounty.BaseBranch = repo.DefaultBranch

	files := map[string]string{}
	for _, path := range []string{"AGENTS.md", "CONTRIBUTING.md", ".github/CONTRIBUTING.md", "docs/CONTRIBUTING.md", ".github/pull_request_template.md"} {
		text, err := getGithubFile(setting.GithubToken, bounty.Repo, path)
		if err != nil {
			return nil, err
		}
		if text != "" {
			files[path] = text
		}
	}
	bounty.AiPolicy, bounty.AiPolicyNote = detectBountyAiPolicy(files)

	paths, err := getGithubTreePaths(setting.GithubToken, bounty.Repo, repo.DefaultBranch)
	if err != nil {
		paths = []string{}
	}
	hasTests, testHint := getBountyTestHint(paths)
	bounty.HasTests = hasTests
	if bounty.TestCommand == "" {
		bounty.TestCommand = testHint
	}

	successRate := 0.3
	if !hasTests {
		successRate = 0.15
	}
	judgement, price, currency, err := judgeBounty(setting, bounty, comments, files, hasTests, testHint)
	addBountyCost(bounty, setting, price, currency)
	if err != nil {
		lines = append(lines, fmt.Sprintf("Model judgement failed: %s", err.Error()))
	}
	if judgement != nil {
		successRate = judgement.SuccessRate
		if judgement.AiPolicy == "Forbidden" || (judgement.AiPolicy == "Allowed" && bounty.AiPolicy == "Unknown") {
			bounty.AiPolicy = judgement.AiPolicy
			if judgement.AiPolicyNote != "" {
				bounty.AiPolicyNote = judgement.AiPolicyNote
			}
		}
		if judgement.TestCommand != "" && testHint == bounty.TestCommand {
			bounty.TestCommand = judgement.TestCommand
		}
		if judgement.Reason != "" {
			lines = append(lines, judgement.Reason)
		}
	}
	bounty.SuccessRate = successRate

	estimatedCost := getAverageBountyWorkCost(setting)
	if estimatedCost == 0 {
		estimatedCost = setting.MaxCostPerBounty / 2
	}
	bounty.EstimatedCost = estimatedCost
	winRate := successRate / (1 + 0.5*float64(bounty.Attempts))
	bounty.ExpectedValue = bounty.Amount*winRate - toUsd(estimatedCost, setting.CostCurrency, setting.CnyPerUsd)

	lines = append(lines, fmt.Sprintf("Others trying: %d. Chance to be merged: %.0f%%, after competition: %.0f%%. Expected value: $%.2f.", bounty.Attempts, successRate*100, winRate*100, bounty.ExpectedValue))

	switch bounty.State {
	case BountyStateFound, BountyStateEvaluated, BountyStateSkipped:
		switch {
		case issue.State != "open":
			bounty.State = BountyStateSkipped
			lines = append(lines, "Skipped: the issue is closed.")
		case bounty.AiPolicy == "Forbidden":
			bounty.State = BountyStateSkipped
			lines = append(lines, "Skipped: the repository does not accept AI contributions.")
		case setting.MaxAttempts > 0 && bounty.Attempts > setting.MaxAttempts:
			bounty.State = BountyStateSkipped
			lines = append(lines, fmt.Sprintf("Skipped: more than %d others are already trying.", setting.MaxAttempts))
		default:
			bounty.State = BountyStateEvaluated
		}
	}

	bounty.EvaluationText = strings.Join(lines, "\n")
	bounty.EvaluatedTime = util.GetCurrentTime()
	bounty.ErrorText = ""
	err = updateBountyCols(bounty, "title", "body", "labels", "amount", "attempts", "repo_stars", "base_branch", "ai_policy", "ai_policy_note", "has_tests", "test_command",
		"success_rate", "estimated_cost", "expected_value", "state", "evaluation_text", "evaluated_time", "cost", "evaluation_cost", "cost_currency", "error_text")
	if err != nil {
		return nil, err
	}
	return bounty, nil
}

// TrackBountyPulls checks the submitted pull requests and moves the merged ones to Merged
// and the closed ones to Rejected; payment is marked by hand.
func TrackBountyPulls() error {
	setting, err := GetBountySetting()
	if err != nil {
		return err
	}
	if setting.GithubToken == "" {
		return nil
	}

	bounties, err := getBountiesByState(BountyStateSubmitted)
	if err != nil {
		return err
	}
	for _, bounty := range bounties {
		if bounty.PrUrl == "" {
			continue
		}
		pull, err := getGithubPull(setting.GithubToken, bounty.PrUrl)
		if err != nil {
			fmt.Printf("bounty: track %s: %s\n", bounty.PrUrl, err.Error())
			continue
		}
		if pull.Merged {
			bounty.State = BountyStateMerged
			bounty.MergedTime = util.GetCurrentTime()
		} else if pull.State == "closed" {
			bounty.State = BountyStateRejected
		} else {
			continue
		}
		if err = updateBountyCols(bounty, "state", "merged_time"); err != nil {
			return err
		}
	}
	return nil
}

func InitBountyRadar() {
	lastScan := time.Time{}
	lastTrack := time.Time{}
	for {
		time.Sleep(time.Minute)

		setting, err := GetBountySetting()
		if err != nil || setting.GithubToken == "" {
			continue
		}

		if time.Since(lastTrack) >= time.Hour {
			lastTrack = time.Now()
			if err = TrackBountyPulls(); err != nil {
				fmt.Printf("bounty: track: %s\n", err.Error())
			}
		}

		interval := setting.RadarIntervalHours
		if !setting.IsEnabled || interval <= 0 {
			continue
		}
		if setting.LastScanTime != "" && lastScan.IsZero() {
			if t, err := time.Parse(time.RFC3339, setting.LastScanTime); err == nil {
				lastScan = t
			}
		}
		if time.Since(lastScan) < time.Duration(interval)*time.Hour {
			continue
		}
		lastScan = time.Now()
		if result, err := ScanBounties(); err != nil {
			fmt.Printf("bounty: scan: %s\n", err.Error())
		} else {
			fmt.Printf("bounty: scan: %s\n", result)
		}
	}
}
