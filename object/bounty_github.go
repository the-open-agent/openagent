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
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/the-open-agent/openagent/conf"
	"github.com/the-open-agent/openagent/proxy"
)

func getGithubApiUrl() string {
	apiUrl := conf.GetConfigString("githubApiUrl")
	if apiUrl == "" {
		apiUrl = "https://api.github.com"
	}
	return strings.TrimRight(apiUrl, "/")
}

func githubRequest(token string, method string, path string, body interface{}, result interface{}) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	requestUrl := getGithubApiUrl() + path
	req, err := http.NewRequestWithContext(ctx, method, requestUrl, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "OpenAgent")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := proxy.GetHttpClient("https://api.github.com").Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNotFound {
		return errGithubNotFound
	}
	if resp.StatusCode >= 300 {
		message := struct {
			Message string `json:"message"`
		}{}
		_ = json.Unmarshal(data, &message)
		if message.Message == "" {
			message.Message = string(data)
		}
		return fmt.Errorf("GitHub %s %s: %d %s", method, path, resp.StatusCode, message.Message)
	}

	if result != nil && len(data) > 0 {
		return json.Unmarshal(data, result)
	}
	return nil
}

var errGithubNotFound = fmt.Errorf("not found on GitHub")

type githubLabel struct {
	Name string `json:"name"`
}

type githubUser struct {
	Login string `json:"login"`
	Id    int64  `json:"id"`
	Type  string `json:"type"`
}

type githubIssue struct {
	HtmlUrl       string         `json:"html_url"`
	Number        int            `json:"number"`
	Title         string         `json:"title"`
	Body          string         `json:"body"`
	State         string         `json:"state"`
	Comments      int            `json:"comments"`
	CreatedAt     string         `json:"created_at"`
	Labels        []*githubLabel `json:"labels"`
	RepositoryUrl string         `json:"repository_url"`
	User          *githubUser    `json:"user"`
	PullRequest   *struct{}      `json:"pull_request"`
}

type githubComment struct {
	Body      string      `json:"body"`
	User      *githubUser `json:"user"`
	CreatedAt string      `json:"created_at"`
}

type githubRepo struct {
	FullName        string      `json:"full_name"`
	StargazersCount int         `json:"stargazers_count"`
	DefaultBranch   string      `json:"default_branch"`
	Archived        bool        `json:"archived"`
	Fork            bool        `json:"fork"`
	CloneUrl        string      `json:"clone_url"`
	Owner           *githubUser `json:"owner"`
}

type githubPull struct {
	HtmlUrl  string `json:"html_url"`
	Number   int    `json:"number"`
	State    string `json:"state"`
	Merged   bool   `json:"merged"`
	MergedAt string `json:"merged_at"`
	ClosedAt string `json:"closed_at"`
}

func getGithubLogin(token string) (string, error) {
	user := githubUser{}
	err := githubRequest(token, "GET", "/user", nil, &user)
	if err != nil {
		return "", err
	}
	return user.Login, nil
}

func getGithubUser(token string) (*githubUser, error) {
	user := githubUser{}
	err := githubRequest(token, "GET", "/user", nil, &user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func searchGithubIssues(token string, query string, perPage int) ([]*githubIssue, error) {
	result := struct {
		Items []*githubIssue `json:"items"`
	}{}
	path := fmt.Sprintf("/search/issues?q=%s&sort=created&order=desc&per_page=%d", url.QueryEscape(query), perPage)
	err := githubRequest(token, "GET", path, nil, &result)
	if err != nil {
		return nil, err
	}
	return result.Items, nil
}

func countGithubIssues(token string, query string) (int, error) {
	result := struct {
		TotalCount int `json:"total_count"`
	}{}
	path := fmt.Sprintf("/search/issues?q=%s&per_page=1", url.QueryEscape(query))
	err := githubRequest(token, "GET", path, nil, &result)
	if err != nil {
		return 0, err
	}
	return result.TotalCount, nil
}

func getGithubIssue(token string, repo string, number int) (*githubIssue, error) {
	issue := githubIssue{}
	err := githubRequest(token, "GET", fmt.Sprintf("/repos/%s/issues/%d", repo, number), nil, &issue)
	if err != nil {
		return nil, err
	}
	return &issue, nil
}

func getGithubIssueComments(token string, repo string, number int) ([]*githubComment, error) {
	comments := []*githubComment{}
	err := githubRequest(token, "GET", fmt.Sprintf("/repos/%s/issues/%d/comments?per_page=100", repo, number), nil, &comments)
	if err != nil {
		return nil, err
	}
	return comments, nil
}

func addGithubIssueComment(token string, repo string, number int, body string) error {
	return githubRequest(token, "POST", fmt.Sprintf("/repos/%s/issues/%d/comments", repo, number), map[string]string{"body": body}, nil)
}

func getGithubRepo(token string, repo string) (*githubRepo, error) {
	result := githubRepo{}
	err := githubRequest(token, "GET", "/repos/"+repo, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// getGithubFile returns "" when the file does not exist.
func getGithubFile(token string, repo string, path string) (string, error) {
	result := struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}{}
	err := githubRequest(token, "GET", fmt.Sprintf("/repos/%s/contents/%s", repo, path), nil, &result)
	if err == errGithubNotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if result.Encoding != "base64" {
		return result.Content, nil
	}
	data, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(result.Content, "\n", ""))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func getGithubTreePaths(token string, repo string, branch string) ([]string, error) {
	result := struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
		} `json:"tree"`
	}{}
	err := githubRequest(token, "GET", fmt.Sprintf("/repos/%s/git/trees/%s?recursive=1", repo, url.PathEscape(branch)), nil, &result)
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for _, item := range result.Tree {
		if item.Type == "blob" {
			paths = append(paths, item.Path)
		}
	}
	return paths, nil
}

func forkGithubRepo(token string, repo string) (*githubRepo, error) {
	fork := githubRepo{}
	err := githubRequest(token, "POST", fmt.Sprintf("/repos/%s/forks", repo), map[string]interface{}{"default_branch_only": true}, &fork)
	if err != nil {
		return nil, err
	}
	for i := 0; i < 30; i++ {
		if _, err = getGithubRepo(token, fork.FullName); err == nil {
			return &fork, nil
		}
		time.Sleep(2 * time.Second)
	}
	return &fork, nil
}

func createGithubPull(token string, repo string, title string, head string, base string, body string) (*githubPull, error) {
	pull := githubPull{}
	request := map[string]interface{}{
		"title":                 title,
		"head":                  head,
		"base":                  base,
		"body":                  body,
		"maintainer_can_modify": true,
	}
	err := githubRequest(token, "POST", fmt.Sprintf("/repos/%s/pulls", repo), request, &pull)
	if err != nil {
		return nil, err
	}
	return &pull, nil
}

func getGithubPull(token string, prUrl string) (*githubPull, error) {
	// https://github.com/<owner>/<repo>/pull/<number>
	parts := strings.Split(strings.TrimPrefix(strings.TrimPrefix(prUrl, "https://"), "http://"), "/")
	if len(parts) < 5 || parts[3] != "pull" {
		return nil, fmt.Errorf("invalid pull request URL: %s", prUrl)
	}
	pull := githubPull{}
	err := githubRequest(token, "GET", fmt.Sprintf("/repos/%s/%s/pulls/%s", parts[1], parts[2], parts[4]), nil, &pull)
	if err != nil {
		return nil, err
	}
	return &pull, nil
}
