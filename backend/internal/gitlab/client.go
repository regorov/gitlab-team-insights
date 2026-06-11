package gitlabclient

import (
	"context"
	"time"

	"github.com/xanzy/go-gitlab"
)

// Client wraps go-gitlab with convenience helpers and sane defaults.
type Client struct {
	raw     *gitlab.Client
	timeout time.Duration
}

// New creates a GitLab API client that respects custom base URLs.
func New(token, baseURL string, timeoutSeconds int) (*Client, error) {
	opts := []gitlab.ClientOptionFunc{}
	if baseURL != "" {
		opts = append(opts, gitlab.WithBaseURL(baseURL))
	}
	raw, err := gitlab.NewClient(token, opts...)
	if err != nil {
		return nil, err
	}
	if timeoutSeconds <= 0 {
		timeoutSeconds = 60
	}
	return &Client{
		raw:     raw,
		timeout: time.Duration(timeoutSeconds) * time.Second,
	}, nil
}

// FetchProject returns project metadata.
func (c *Client) FetchProject(ctx context.Context, projectID int) (*gitlab.Project, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	project, _, err := c.raw.Projects.GetProject(projectID, nil, gitlab.WithContext(ctx))
	return project, err
}

// ListCommits fetches commits for a project in the given period.
func (c *Client) ListCommits(ctx context.Context, projectID int, since, until time.Time) ([]*gitlab.Commit, error) {
	var (
		page    = 1
		results []*gitlab.Commit
	)
	for {
		opts := &gitlab.ListCommitsOptions{
			Since:     &since,
			Until:     &until,
			WithStats: gitlab.Ptr(true),
			ListOptions: gitlab.ListOptions{
				Page:    page,
				PerPage: 100,
			},
		}
		ctxWithTimeout, cancel := context.WithTimeout(ctx, c.timeout)
		commits, resp, err := c.raw.Commits.ListCommits(projectID, opts, gitlab.WithContext(ctxWithTimeout))
		cancel()
		if err != nil {
			return nil, err
		}
		results = append(results, commits...)
		if resp == nil || resp.NextPage == 0 {
			break
		}
		page = resp.NextPage
	}
	return results, nil
}

// ListMergeRequests fetches merge requests for a project during the time range.
func (c *Client) ListMergeRequests(ctx context.Context, projectID int, since, until time.Time) ([]*gitlab.MergeRequest, error) {
	var (
		page    = 1
		results []*gitlab.MergeRequest
	)
	for {
		opts := &gitlab.ListProjectMergeRequestsOptions{
			UpdatedAfter:  &since,
			UpdatedBefore: &until,
			ListOptions: gitlab.ListOptions{
				Page:    page,
				PerPage: 100,
			},
		}
		ctxWithTimeout, cancel := context.WithTimeout(ctx, c.timeout)
		mrs, resp, err := c.raw.MergeRequests.ListProjectMergeRequests(projectID, opts, gitlab.WithContext(ctxWithTimeout))
		cancel()
		if err != nil {
			return nil, err
		}
		results = append(results, mrs...)
		if resp == nil || resp.NextPage == 0 {
			break
		}
		page = resp.NextPage
	}
	return results, nil
}

// ListGroupProjects returns IDs of projects in a group.
func (c *Client) ListGroupProjects(ctx context.Context, groupID int) ([]int, error) {
	var (
		page    = 1
		results []int
	)
	for {
		opts := &gitlab.ListGroupProjectsOptions{
			ListOptions: gitlab.ListOptions{
				Page:    page,
				PerPage: 100,
			},
			IncludeSubGroups: gitlab.Bool(true),
		}
		ctxWithTimeout, cancel := context.WithTimeout(ctx, c.timeout)
		projects, resp, err := c.raw.Groups.ListGroupProjects(groupID, opts, gitlab.WithContext(ctxWithTimeout))
		cancel()
		if err != nil {
			return nil, err
		}
		for _, project := range projects {
			results = append(results, project.ID)
		}
		if resp == nil || resp.NextPage == 0 {
			break
		}
		page = resp.NextPage
	}
	return results, nil
}

// CurrentUser checks the token validity by hitting /user endpoint.
func (c *Client) CurrentUser(ctx context.Context) (*gitlab.User, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	user, _, err := c.raw.Users.CurrentUser(gitlab.WithContext(ctx))
	return user, err
}
