package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/schollz/progressbar/v3"
)

type GitLabClient struct {
	BaseURL     string
	Token       string
	HTTPClient  *http.Client
	AllBranches bool
}

type Project struct {
	ID                int    `json:"id"`
	PathWithNamespace string `json:"path_with_namespace"`
}

type SearchResult struct {
	Basename  string `json:"basename"`
	Data      string `json:"data"`
	Path      string `json:"path"`
	Filename  string `json:"filename"`
	Ref       string `json:"ref"`
	Startline int    `json:"startline"`
	ProjectID int    `json:"project_id"`
	// 运行时填充
	ProjectPath string `json:"-"`
}

func NewGitLabClient(baseURL, token string) *GitLabClient {
	return &GitLabClient{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   token,
		HTTPClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *GitLabClient) Search(ctx context.Context, query string, group string, projects []string, filename, extension string) ([]SearchResult, error) {
	// 尝试全局/group 搜索
	results, err := c.searchGlobal(ctx, query, group, filename, extension)
	if err == nil {
		return results, nil
	}

	// fallback: 逐项目搜索
	fmt.Printf("全局搜索不可用 (%v)，降级到逐项目搜索...\n", err)
	return c.searchByProjects(ctx, query, group, projects, filename, extension)
}

func (c *GitLabClient) searchGlobal(ctx context.Context, query, group, filename, extension string) ([]SearchResult, error) {
	params := url.Values{"scope": {"blobs"}, "search": {query}, "per_page": {"100"}}
	if filename != "" {
		params.Set("filename", filename)
	}
	if extension != "" {
		params.Set("filename", "*."+strings.TrimPrefix(extension, "."))
	}

	var endpoint string
	if group != "" {
		endpoint = fmt.Sprintf("/groups/%s/search", url.PathEscape(group))
	} else {
		endpoint = "/search"
	}

	body, statusCode, err := c.doRequest(ctx, endpoint, params)
	if err != nil {
		return nil, err
	}
	if statusCode == 403 || statusCode == 404 {
		return nil, fmt.Errorf("HTTP %d", statusCode)
	}

	var results []SearchResult
	if err := json.Unmarshal(body, &results); err != nil {
		return nil, err
	}
	return results, nil
}

func (c *GitLabClient) searchByProjects(ctx context.Context, query, group string, projectFilters []string, filename, extension string) ([]SearchResult, error) {
	projectList, err := c.resolveProjects(ctx, group, projectFilters)
	if err != nil {
		return nil, err
	}

	bar := progressbar.NewOptions(len(projectList),
		progressbar.OptionSetDescription("搜索项目"),
		progressbar.OptionSetWriter(os.Stderr),
		progressbar.OptionShowCount(),
		progressbar.OptionClearOnFinish(),
	)

	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		results []SearchResult
		sem     = make(chan struct{}, 10)
	)

	for _, proj := range projectList {
		wg.Add(1)
		go func(p Project) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			refs := []string{""}
			if c.AllBranches {
				if branches, err := c.listBranches(ctx, p.ID); err == nil && len(branches) > 0 {
					refs = branches
				}
			}

			for _, ref := range refs {
				r, err := c.searchProject(ctx, p.ID, query, filename, extension, ref)
				if err != nil {
					continue
				}
				mu.Lock()
				for i := range r {
					r[i].ProjectPath = p.PathWithNamespace
					if ref != "" {
						r[i].Ref = ref
					}
				}
				results = append(results, r...)
				mu.Unlock()
			}
			bar.Add(1)
		}(proj)
	}

	wg.Wait()
	bar.Finish()
	return results, nil
}

func (c *GitLabClient) searchProject(ctx context.Context, projectID int, query, filename, extension, ref string) ([]SearchResult, error) {
	params := url.Values{"scope": {"blobs"}, "search": {query}, "per_page": {"100"}}
	if filename != "" {
		params.Set("filename", filename)
	}
	if extension != "" {
		params.Set("filename", "*."+strings.TrimPrefix(extension, "."))
	}
	if ref != "" {
		params.Set("ref", ref)
	}

	endpoint := fmt.Sprintf("/projects/%d/search", projectID)
	body, statusCode, err := c.doRequest(ctx, endpoint, params)
	if err != nil || statusCode >= 400 {
		return nil, fmt.Errorf("search failed: %v (status %d)", err, statusCode)
	}

	var results []SearchResult
	if err := json.Unmarshal(body, &results); err != nil {
		return nil, err
	}
	return results, nil
}

func (c *GitLabClient) resolveProjects(ctx context.Context, group string, projectFilters []string) ([]Project, error) {
	if len(projectFilters) > 0 {
		var projects []Project
		for _, pf := range projectFilters {
			p, err := c.getProject(ctx, pf)
			if err != nil {
				return nil, fmt.Errorf("获取项目 %s 失败: %w", pf, err)
			}
			projects = append(projects, p)
		}
		return projects, nil
	}

	if group != "" {
		return c.listGroupProjects(ctx, group)
	}

	return c.listUserProjects(ctx)
}

func (c *GitLabClient) listBranches(ctx context.Context, projectID int) ([]string, error) {
	endpoint := fmt.Sprintf("/projects/%d/repository/branches?per_page=100", projectID)
	body, _, err := c.doRequest(ctx, endpoint, nil)
	if err != nil {
		return nil, err
	}
	var branches []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &branches); err != nil {
		return nil, err
	}
	names := make([]string, len(branches))
	for i, b := range branches {
		names[i] = b.Name
	}
	return names, nil
}

func (c *GitLabClient) getProject(ctx context.Context, idOrPath string) (Project, error) {
	endpoint := fmt.Sprintf("/projects/%s", url.PathEscape(idOrPath))
	body, _, err := c.doRequest(ctx, endpoint, nil)
	if err != nil {
		return Project{}, err
	}
	var p Project
	return p, json.Unmarshal(body, &p)
}

func (c *GitLabClient) listGroupProjects(ctx context.Context, group string) ([]Project, error) {
	endpoint := fmt.Sprintf("/groups/%s/projects", url.PathEscape(group))
	return c.paginateProjects(ctx, endpoint)
}

func (c *GitLabClient) listUserProjects(ctx context.Context) ([]Project, error) {
	return c.paginateProjects(ctx, "/projects?membership=true")
}

func (c *GitLabClient) paginateProjects(ctx context.Context, endpoint string) ([]Project, error) {
	var all []Project
	page := 1
	for {
		sep := "?"
		if strings.Contains(endpoint, "?") {
			sep = "&"
		}
		url := fmt.Sprintf("%s%sper_page=100&page=%d", endpoint, sep, page)
		body, _, err := c.doRequest(ctx, url, nil)
		if err != nil {
			return nil, err
		}
		var batch []Project
		if err := json.Unmarshal(body, &batch); err != nil {
			return nil, err
		}
		if len(batch) == 0 {
			break
		}
		all = append(all, batch...)
		page++
	}
	return all, nil
}

func (c *GitLabClient) doRequest(ctx context.Context, endpoint string, params url.Values) ([]byte, int, error) {
	u := c.BaseURL + "/api/v4" + endpoint
	if params != nil {
		sep := "?"
		if strings.Contains(u, "?") {
			sep = "&"
		}
		u += sep + params.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("PRIVATE-TOKEN", c.Token)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}

	if resp.StatusCode >= 400 {
		return body, resp.StatusCode, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(body), 200))
	}
	return body, resp.StatusCode, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
