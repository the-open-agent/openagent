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
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/the-open-agent/openagent/conf"
	"github.com/the-open-agent/openagent/proxy"
	"github.com/the-open-agent/openagent/util"
)

const bountyDiffLimit = 200000

var bountyPrDescriptionRegex = regexp.MustCompile(`(?m)^[\s*>_#-]*PR_DESCRIPTION\**\s*:\**[ \t]*`)

var bountyTestCommandRegex = regexp.MustCompile("(?m)^[\\s*>_-]*TEST_COMMAND\\**\\s*:\\s*\\**\\s*`?([^`\\n]*?)`?\\s*$")

func runBountyCommand(dir string, timeout time.Duration, secret string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	output, err := cmd.CombinedOutput()
	text := string(output)
	if secret != "" {
		text = strings.ReplaceAll(text, secret, "***")
	}
	if ctx.Err() == context.DeadlineExceeded {
		return text, fmt.Errorf("timed out after %s", timeout)
	}
	if err != nil {
		message := strings.TrimSpace(text)
		if secret != "" {
			message = strings.ReplaceAll(message, secret, "***")
		}
		return text, fmt.Errorf("%s %s: %s %s", name, strings.Join(args, " "), err.Error(), truncateBountyText(message, 2000))
	}
	return text, nil
}

func getGitProxyArgs() []string {
	address := proxy.GetActiveSocks5ProxyAddress()
	if address == "" {
		return []string{}
	}
	return []string{"-c", "http.proxy=socks5h://" + address}
}

func getGithubGitUrl() string {
	gitUrl := conf.GetConfigString("githubGitUrl")
	if gitUrl == "" {
		gitUrl = "https://github.com"
	}
	return strings.TrimRight(gitUrl, "/")
}

func runBountyGit(dir string, timeout time.Duration, secret string, args ...string) (string, error) {
	return runBountyCommand(dir, timeout, secret, "git", append(getGitProxyArgs(), args...)...)
}

func StoreHasShellTool(store *Store) bool {
	if store == nil || IsToolTypeDisabled("shell") {
		return false
	}
	toolNames := store.Tools
	if len(toolNames) == 1 && toolNames[0] == allToolsSelection {
		tools, err := GetTools(store.Owner)
		if err != nil {
			return false
		}
		for _, t := range tools {
			if t.Type == "shell" {
				return true
			}
		}
		return false
	}
	for _, name := range toolNames {
		t, err := GetTool(util.GetIdFromOwnerAndName(store.Owner, name))
		if err == nil && t != nil && t.Type == "shell" {
			return true
		}
	}
	return false
}

// PrepareBountyWorkdir clones the repository into the bounty's own folder and checks out
// a branch for it; a folder that is already there is kept, so follow-up rounds continue
// from what the agent did before.
func PrepareBountyWorkdir(bounty *Bounty) error {
	workdir := filepath.Join(getBountyWorkRoot(), bounty.Name)
	branch := fmt.Sprintf("openagent/bounty-%d", bounty.IssueNumber)
	if _, err := os.Stat(filepath.Join(workdir, ".git")); err == nil {
		bounty.Workdir = workdir
		if bounty.Branch == "" {
			bounty.Branch = branch
		}
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(workdir), 0o755); err != nil {
		return err
	}
	_ = os.RemoveAll(workdir)

	cloneUrl := fmt.Sprintf("%s/%s.git", getGithubGitUrl(), bounty.Repo)
	args := []string{"clone", "--depth", "50"}
	if bounty.BaseBranch != "" {
		args = append(args, "--branch", bounty.BaseBranch)
	}
	args = append(args, cloneUrl, workdir)
	if _, err := runBountyGit(getBountyWorkRoot(), 15*time.Minute, "", args...); err != nil {
		return err
	}
	if bounty.BaseBranch == "" {
		output, err := runBountyGit(workdir, time.Minute, "", "rev-parse", "--abbrev-ref", "HEAD")
		if err != nil {
			return err
		}
		bounty.BaseBranch = strings.TrimSpace(output)
	}
	if _, err := runBountyGit(workdir, time.Minute, "", "checkout", "-b", branch); err != nil {
		return err
	}

	bounty.Workdir = workdir
	bounty.Branch = branch
	return nil
}

const bountyReplyFormat = `
When you are done, reply in this order:
1. Notes for the owner: what you changed, what you could not do, anything they should check.
2. A line with only PR_DESCRIPTION: and below it the pull request description for the maintainers, covering the whole change so far: what was wrong, what you changed and how you tested it. Do not mention the owner, these rules, the bounty or that the change is uncommitted.
3. A last line: TEST_COMMAND: <the shell command, run from the repository root, that runs the tests you used>
If you could not solve the issue, explain why and end with TEST_COMMAND: none
`

func GetBountyWorkPrompt(bounty *Bounty) (string, error) {
	setting, err := GetBountySetting()
	if err != nil {
		return "", err
	}

	var builder strings.Builder
	if bounty.Summary != "" {
		builder.WriteString("Continue working on the same bounty in the same folder.\n")
		if bounty.Instruction != "" {
			builder.WriteString(fmt.Sprintf("\nThe owner says:\n%s\n", bounty.Instruction))
		}
		if bounty.TestCommand != "" && !bounty.TestPassed && bounty.TestOutput != "" {
			builder.WriteString(fmt.Sprintf("\nThe tests still fail. `%s` printed:\n```\n%s\n```\n", bounty.TestCommand, truncateBountyText(lastLines(bounty.TestOutput, 120), 8000)))
		}
		builder.WriteString(fmt.Sprintf("\nThe same rules apply: work only inside %s, and do not commit, push or contact anyone.\n", bounty.Workdir))
		builder.WriteString(bountyReplyFormat)
		return builder.String(), nil
	}

	builder.WriteString(fmt.Sprintf("You are working on a paid bounty: %s\n\nRepository: %s\nIssue #%d: %s\nBounty: $%.0f\n\n", bounty.Url, bounty.Repo, bounty.IssueNumber, bounty.Title, bounty.Amount))
	builder.WriteString(fmt.Sprintf("Issue description:\n%s\n", truncateBountyText(bounty.Body, 12000)))
	if setting.GithubToken != "" {
		comments, err := getGithubIssueComments(setting.GithubToken, bounty.Repo, bounty.IssueNumber)
		if err == nil && len(comments) > 0 {
			builder.WriteString("\nComments on the issue:\n")
			start := 0
			if len(comments) > 20 {
				start = len(comments) - 20
			}
			for _, comment := range comments[start:] {
				login := ""
				if comment.User != nil {
					login = comment.User.Login
				}
				builder.WriteString(fmt.Sprintf("- %s: %s\n", login, truncateBountyText(comment.Body, 1500)))
			}
		}
	}

	builder.WriteString(fmt.Sprintf(`
The repository is cloned at %s on the branch %s, made from %s.

Rules:
- Run every shell command with its working directory set to %s, and only read and change files inside it.
- Do not commit, push, open pull requests, comment on GitHub or contact anyone. The owner reviews your change and submits it.
- Keep the change small and focused on the issue. Follow the project's code style and its CONTRIBUTING rules.
- If the project has tests, add or update tests for the change, and run the relevant tests until they pass.
- Do not spend effort on parts that need things you cannot reach, such as accounts, paid services, hardware or a demo video; say so instead.

`, bounty.Workdir, bounty.Branch, bounty.BaseBranch, bounty.Workdir))
	builder.WriteString(bountyReplyFormat)
	if bounty.TestCommand != "" {
		builder.WriteString(fmt.Sprintf("\nThe tests probably run with: %s\n", bounty.TestCommand))
	}
	return builder.String(), nil
}

func lastLines(text string, count int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) <= count {
		return text
	}
	return strings.Join(lines[len(lines)-count:], "\n")
}

func getBountyTestCommandFromAnswer(answer string) string {
	matches := bountyTestCommandRegex.FindAllStringSubmatch(answer, -1)
	if len(matches) == 0 {
		return ""
	}
	command := strings.TrimSpace(matches[len(matches)-1][1])
	if strings.EqualFold(command, "none") {
		return ""
	}
	return command
}

func getBountyDiff(workdir string, baseBranch string) (string, error) {
	if _, err := runBountyGit(workdir, time.Minute, "", "add", "-A"); err != nil {
		return "", err
	}
	base := "HEAD"
	if baseBranch != "" {
		base = "origin/" + baseBranch
	}
	diff, err := runBountyGit(workdir, time.Minute, "", "diff", "--cached", "--stat", "--patch", base)
	if err != nil {
		return "", err
	}
	if len(diff) > bountyDiffLimit {
		diff = diff[:bountyDiffLimit] + "\n... (diff truncated)"
	}
	return diff, nil
}

func RunBountyTests(bounty *Bounty, setting *BountySetting) {
	if bounty.TestCommand == "" || bounty.Workdir == "" {
		bounty.TestPassed = false
		bounty.TestOutput = "No test command: set one on the bounty page and run the tests again."
		return
	}

	// the reviewed change is staged, so what the tests leave behind can be thrown away
	diff, err := getBountyDiff(bounty.Workdir, bounty.BaseBranch)
	if err != nil {
		bounty.TestPassed = false
		bounty.TestOutput = err.Error()
		return
	}
	bounty.Diff = diff

	shell, flag := "sh", "-c"
	if runtime.GOOS == "windows" {
		shell, flag = "cmd", "/C"
	}
	output, err := runBountyCommand(bounty.Workdir, time.Duration(setting.TestTimeout)*time.Minute, "", shell, flag, bounty.TestCommand)
	text := truncateBountyText(lastLines(output, 400), 40000)
	if err != nil {
		text += "\n\n" + err.Error()
	}
	bounty.TestPassed = err == nil
	bounty.TestOutput = text

	if _, err = runBountyGit(bounty.Workdir, time.Minute, "", "checkout", "--", "."); err == nil {
		_, err = runBountyGit(bounty.Workdir, time.Minute, "", "clean", "-fd")
	}
	if err != nil {
		bounty.TestPassed = false
		bounty.TestOutput += "\n\nFailed to clean up after the tests: " + err.Error()
	}
}

// FinishBountyWork records what a round of work produced: the agent's answer, the cost
// of the chat, the diff and the result of running the tests ourselves.
func FinishBountyWork(id string, canceledReason string) error {
	bounty, err := GetBounty(id)
	if err != nil {
		return err
	}
	if bounty == nil {
		return fmt.Errorf("the bounty: %s is not found", id)
	}
	setting, err := GetBountySetting()
	if err != nil {
		return err
	}

	errorTexts := []string{}
	if canceledReason != "" {
		errorTexts = append(errorTexts, canceledReason)
	}

	chat, err := GetChat(util.GetIdFromOwnerAndName("admin", bounty.Chat))
	if err == nil && chat != nil {
		bounty.Cost = bounty.EvaluationCost + ConvertBountyCost(bounty, setting, chat.Price, chat.Currency)
	}

	previousPrBody := GetDefaultBountyPrBody(bounty)
	answer, err := GetMessage(util.GetIdFromOwnerAndName("admin", bounty.AnswerMessage))
	if err == nil && answer != nil {
		if answer.Text != "" {
			bounty.Summary = truncateBountyText(answer.Text, 20000)
			if command := getBountyTestCommandFromAnswer(answer.Text); command != "" {
				bounty.TestCommand = command
			}
		}
		if answer.ErrorText != "" {
			errorTexts = append(errorTexts, answer.ErrorText)
		}
	}

	diff, err := getBountyDiff(bounty.Workdir, bounty.BaseBranch)
	if err != nil {
		errorTexts = append(errorTexts, err.Error())
	}
	bounty.Diff = diff

	if strings.TrimSpace(diff) == "" {
		bounty.TestPassed = false
		bounty.TestOutput = ""
		bounty.State = BountyStateFailed
		errorTexts = append(errorTexts, "The agent did not change any file.")
	} else {
		RunBountyTests(bounty, setting)
		bounty.State = BountyStateReady
	}

	if bounty.PrTitle == "" {
		bounty.PrTitle = fmt.Sprintf("Fix #%d: %s", bounty.IssueNumber, bounty.Title)
	}
	if bounty.PrBody == "" || bounty.PrBody == previousPrBody {
		bounty.PrBody = GetDefaultBountyPrBody(bounty)
	}

	bounty.ErrorText = strings.Join(errorTexts, "\n")
	return updateBountyCols(bounty, "cost", "summary", "test_command", "diff", "test_passed", "test_output", "state", "pr_title", "pr_body", "error_text")
}

func getBountyPrDescription(summary string) string {
	if loc := bountyPrDescriptionRegex.FindAllStringIndex(summary, -1); len(loc) > 0 {
		summary = summary[loc[len(loc)-1][1]:]
	}
	summary = bountyTestCommandRegex.ReplaceAllString(summary, "")
	return strings.TrimSpace(summary)
}

func GetDefaultBountyPrBody(bounty *Bounty) string {
	summary := getBountyPrDescription(bounty.Summary)
	lines := []string{}
	if bounty.Source == "Algora" {
		lines = append(lines, fmt.Sprintf("/claim #%d", bounty.IssueNumber))
	}
	closesRegex := regexp.MustCompile(fmt.Sprintf(`(?i)\b(close[sd]?|fix(e[sd])?|resolve[sd]?)\s+#%d\b`, bounty.IssueNumber))
	if !closesRegex.MatchString(summary) {
		lines = append(lines, fmt.Sprintf("Closes #%d", bounty.IssueNumber))
	}
	lines = append(lines, "", summary, "")
	if bounty.TestCommand != "" {
		lines = append(lines, fmt.Sprintf("Tested with `%s`.", bounty.TestCommand), "")
	}
	lines = append(lines, "This pull request was written with the help of an AI coding agent (OpenAgent). I reviewed the change before submitting it.")
	return strings.Join(lines, "\n")
}

// SubmitBounty pushes the branch to the owner's fork and opens the pull request. It is
// only called when the owner clicks submit on the page.
func SubmitBounty(id string, prTitle string, prBody string, postAttempt bool) (*Bounty, error) {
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

	switch {
	case setting.GithubToken == "":
		return nil, fmt.Errorf("the GitHub token is not set in the bounty settings")
	case bounty.State != BountyStateReady:
		return nil, fmt.Errorf("only a bounty in the Ready state can be submitted, this one is %s", bounty.State)
	case !bounty.TestPassed:
		return nil, fmt.Errorf("the tests have not passed, run them again after fixing")
	case bounty.AiPolicy == "Forbidden":
		return nil, fmt.Errorf("the repository does not accept AI contributions")
	case strings.TrimSpace(prTitle) == "":
		return nil, fmt.Errorf("the pull request title is empty")
	}

	others, err := getBountiesByState(BountyStateSubmitted)
	if err != nil {
		return nil, err
	}
	for _, other := range others {
		if strings.EqualFold(other.Repo, bounty.Repo) && other.Name != bounty.Name {
			return nil, fmt.Errorf("there is already an open pull request in %s from %s, wait until it is merged or closed", bounty.Repo, other.Name)
		}
	}

	issue, err := getGithubIssue(setting.GithubToken, bounty.Repo, bounty.IssueNumber)
	if err != nil {
		return nil, err
	}
	if issue.State != "open" {
		return nil, fmt.Errorf("the issue has been closed")
	}

	user, err := getGithubUser(setting.GithubToken)
	if err != nil {
		return nil, err
	}

	workdir := bounty.Workdir
	diff, err := getBountyDiff(workdir, bounty.BaseBranch)
	if err != nil {
		return nil, err
	}
	if diff != bounty.Diff {
		return nil, fmt.Errorf("the files changed after the review, run the tests again to see the current change")
	}
	status, err := runBountyGit(workdir, time.Minute, "", "status", "--porcelain")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(status) != "" {
		email := fmt.Sprintf("%d+%s@users.noreply.github.com", user.Id, user.Login)
		_, err = runBountyGit(workdir, time.Minute, "", "-c", "user.name="+user.Login, "-c", "user.email="+email, "commit", "-m", prTitle)
		if err != nil {
			return nil, err
		}
	}
	ahead, err := runBountyGit(workdir, time.Minute, "", "rev-list", "--count", "origin/"+bounty.BaseBranch+"..HEAD")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(ahead) == "0" {
		return nil, fmt.Errorf("the branch has no changes to submit")
	}

	fork, err := forkGithubRepo(setting.GithubToken, bounty.Repo)
	if err != nil {
		return nil, err
	}

	pushUrl := fmt.Sprintf("%s/%s.git", getGithubGitUrl(), fork.FullName)
	if strings.HasPrefix(pushUrl, "https://") {
		pushUrl = fmt.Sprintf("https://%s:%s@%s", user.Login, setting.GithubToken, strings.TrimPrefix(pushUrl, "https://"))
	}
	if _, err = runBountyGit(workdir, 10*time.Minute, setting.GithubToken, "push", "--force", pushUrl, "HEAD:refs/heads/"+bounty.Branch); err != nil {
		return nil, err
	}

	if postAttempt && bounty.Source == "Algora" {
		if err = addGithubIssueComment(setting.GithubToken, bounty.Repo, bounty.IssueNumber, fmt.Sprintf("/attempt #%d", bounty.IssueNumber)); err != nil {
			return nil, err
		}
	}

	headOwner := user.Login
	if fork.Owner != nil && fork.Owner.Login != "" {
		headOwner = fork.Owner.Login
	}
	pull, err := createGithubPull(setting.GithubToken, bounty.Repo, prTitle, headOwner+":"+bounty.Branch, bounty.BaseBranch, prBody)
	if err != nil {
		return nil, err
	}

	bounty.PrTitle = prTitle
	bounty.PrBody = prBody
	bounty.PrUrl = pull.HtmlUrl
	bounty.SubmittedTime = util.GetCurrentTime()
	bounty.State = BountyStateSubmitted
	bounty.ErrorText = ""
	err = updateBountyCols(bounty, "pr_title", "pr_body", "pr_url", "submitted_time", "state", "error_text")
	if err != nil {
		return nil, err
	}
	return bounty, nil
}

// ResetInterruptedBounties marks the work that a restart cut off as failed.
func ResetInterruptedBounties() {
	bounties, err := getBountiesByState(BountyStateWorking)
	if err != nil {
		return
	}
	for _, bounty := range bounties {
		bounty.State = BountyStateFailed
		bounty.ErrorText = "The work was interrupted by a restart of OpenAgent."
		_ = updateBountyCols(bounty, "state", "error_text")
	}
}

func GetMonthBountyCost(setting *BountySetting) (float64, error) {
	return getMonthBountyCost(setting)
}

func UpdateBountyWorkStart(bounty *Bounty) error {
	return updateBountyCols(bounty, "state", "store", "chat", "answer_message", "workdir", "branch", "base_branch", "work_started_time", "instruction", "error_text", "cost_currency")
}

func UpdateBountyTestResult(bounty *Bounty) error {
	return updateBountyCols(bounty, "test_command", "test_passed", "test_output", "diff")
}

func UpdateBountyError(bounty *Bounty) error {
	return updateBountyCols(bounty, "state", "error_text")
}
