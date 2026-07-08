package jira

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type SubtaskRef struct {
	Key    string `json:"key"`
	Fields struct {
		Summary string `json:"summary"`
	} `json:"fields"`
}

type Issue struct {
	Key    string `json:"key"`
	Fields struct {
		Summary     string `json:"summary"`
		Description string `json:"description"`
		Status      struct {
			Name string `json:"name"`
		} `json:"status"`
		Parent *struct {
			Key string `json:"key"`
		} `json:"parent"`
		Subtasks []SubtaskRef `json:"subtasks"`
	} `json:"fields"`

	// rawFields holds every field of the issue as raw JSON, used to read
	// configured custom fields (e.g. acceptance criteria) by their IDs.
	rawFields map[string]json.RawMessage
}

// CustomText returns a text custom field by its ID (e.g. "customfield_10101").
// Returns "" if the field is absent, null, or not a plain string.
func (i *Issue) CustomText(fieldID string) string {
	if fieldID == "" || i.rawFields == nil {
		return ""
	}
	raw, ok := i.rawFields[fieldID]
	if !ok {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return s
}

type CommentAuthor struct {
	DisplayName string `json:"displayName"`
}

type Comment struct {
	Author  CommentAuthor `json:"author"`
	Body    string        `json:"body"`
	Created string        `json:"created"`
}

type commentsResponse struct {
	Comments []Comment `json:"comments"`
}

// User represents the authenticated account (/myself).
type User struct {
	Name        string `json:"name"`      // Jira Server/DC
	AccountID   string `json:"accountId"` // Jira Cloud
	DisplayName string `json:"displayName"`
}

// Transition is an available workflow transition for an issue.
type Transition struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	To   struct {
		Name string `json:"name"`
	} `json:"to"`
}

type transitionsResponse struct {
	Transitions []Transition `json:"transitions"`
}

type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

func NewClient(baseURL, token string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// do performs an HTTP request against the Jira REST API. If body is non-nil it
// is marshalled as JSON. Returns the response body for 2xx statuses, or a
// human-readable error otherwise.
func (c *Client) do(method, path string, body any) ([]byte, error) {
	url := c.baseURL + path

	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encoding request body: %w", err)
		}
		reader = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot connect to Jira at %s — check that the URL is correct and the server is reachable: %w", c.baseURL, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response body: %w", err)
	}

	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		// ok
	case http.StatusUnauthorized:
		return nil, fmt.Errorf("authentication failed (401) — your token is invalid or expired. Update it in ~/.config/jira-ai-planer/config.json")
	case http.StatusForbidden:
		return nil, fmt.Errorf("access denied (403) — your token does not have permission for this resource. Check token scopes or update it in ~/.config/jira-ai-planer/config.json")
	case http.StatusNotFound:
		return nil, fmt.Errorf("not found (404) — issue or resource %s does not exist in Jira", path)
	default:
		return nil, fmt.Errorf("Jira API returned status %d for %s %s: %s", resp.StatusCode, method, path, string(respBody))
	}

	return respBody, nil
}

func (c *Client) GetIssue(issueKey string) (*Issue, error) {
	path := fmt.Sprintf("/rest/api/2/issue/%s", issueKey)

	data, err := c.do("GET", path, nil)
	if err != nil {
		return nil, fmt.Errorf("fetching issue %s: %w", issueKey, err)
	}

	var issue Issue
	if err := json.Unmarshal(data, &issue); err != nil {
		return nil, fmt.Errorf("parsing issue %s: %w", issueKey, err)
	}

	// Second pass: capture all fields as raw JSON for custom-field access.
	var envelope struct {
		Fields map[string]json.RawMessage `json:"fields"`
	}
	if err := json.Unmarshal(data, &envelope); err == nil {
		issue.rawFields = envelope.Fields
	}

	return &issue, nil
}

func (c *Client) GetComments(issueKey string) ([]Comment, error) {
	path := fmt.Sprintf("/rest/api/2/issue/%s/comment", issueKey)

	data, err := c.do("GET", path, nil)
	if err != nil {
		return nil, fmt.Errorf("fetching comments for %s: %w", issueKey, err)
	}

	var cr commentsResponse
	if err := json.Unmarshal(data, &cr); err != nil {
		return nil, fmt.Errorf("parsing comments for %s: %w", issueKey, err)
	}

	return cr.Comments, nil
}

// GetMyself returns the account associated with the current token.
func (c *Client) GetMyself() (*User, error) {
	data, err := c.do("GET", "/rest/api/2/myself", nil)
	if err != nil {
		return nil, fmt.Errorf("fetching current user: %w", err)
	}

	var user User
	if err := json.Unmarshal(data, &user); err != nil {
		return nil, fmt.Errorf("parsing current user: %w", err)
	}

	return &user, nil
}

// GetTransitions returns the workflow transitions currently available for an issue.
func (c *Client) GetTransitions(issueKey string) ([]Transition, error) {
	path := fmt.Sprintf("/rest/api/2/issue/%s/transitions", issueKey)

	data, err := c.do("GET", path, nil)
	if err != nil {
		return nil, fmt.Errorf("fetching transitions for %s: %w", issueKey, err)
	}

	var tr transitionsResponse
	if err := json.Unmarshal(data, &tr); err != nil {
		return nil, fmt.Errorf("parsing transitions for %s: %w", issueKey, err)
	}

	return tr.Transitions, nil
}

// SetStatus moves an issue to the named target status by finding the matching
// transition (case-insensitive). Returns an error listing the available target
// statuses when no transition leads to statusName.
func (c *Client) SetStatus(issueKey, statusName string) error {
	transitions, err := c.GetTransitions(issueKey)
	if err != nil {
		return err
	}

	var match *Transition
	var available []string
	for i := range transitions {
		available = append(available, transitions[i].To.Name)
		if strings.EqualFold(transitions[i].To.Name, statusName) {
			match = &transitions[i]
		}
	}

	if match == nil {
		if len(available) == 0 {
			return fmt.Errorf("no transitions available for %s", issueKey)
		}
		return fmt.Errorf("no transition to status %q for %s; available: %s", statusName, issueKey, strings.Join(available, ", "))
	}

	path := fmt.Sprintf("/rest/api/2/issue/%s/transitions", issueKey)
	body := map[string]any{
		"transition": map[string]string{"id": match.ID},
	}
	if _, err := c.do("POST", path, body); err != nil {
		return fmt.Errorf("transitioning %s to %q: %w", issueKey, statusName, err)
	}

	return nil
}

// CreateSubtask creates a sub-task under parentKey and returns the new issue key.
func (c *Client) CreateSubtask(parentKey, projectKey, issueType, summary, description string) (string, error) {
	fields := map[string]any{
		"project":   map[string]string{"key": projectKey},
		"parent":    map[string]string{"key": parentKey},
		"issuetype": map[string]string{"name": issueType},
		"summary":   summary,
	}
	if description != "" {
		fields["description"] = description
	}

	data, err := c.do("POST", "/rest/api/2/issue", map[string]any{"fields": fields})
	if err != nil {
		return "", fmt.Errorf("creating subtask under %s: %w", parentKey, err)
	}

	var created struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(data, &created); err != nil {
		return "", fmt.Errorf("parsing created subtask: %w", err)
	}

	return created.Key, nil
}

// SprintIssue is a compact issue view for sprint listings.
type SprintIssue struct {
	Key      string
	Summary  string
	Status   string
	Assignee string
}

type searchResponse struct {
	StartAt int `json:"startAt"`
	Total   int `json:"total"`
	Issues  []struct {
		Key    string `json:"key"`
		Fields struct {
			Summary string `json:"summary"`
			Status  struct {
				Name string `json:"name"`
			} `json:"status"`
			Assignee *struct {
				DisplayName string `json:"displayName"`
			} `json:"assignee"`
		} `json:"fields"`
	} `json:"issues"`
}

// activeSprintJQL builds the JQL for active-sprint root issues.
// standardIssueTypes() excludes sub-tasks, leaving only root issues.
func activeSprintJQL(prefix string, openOnly bool) string {
	jql := prefix + "sprint in openSprints() AND issuetype in standardIssueTypes()"
	if openOnly {
		jql += " AND statusCategory != Done"
	}
	return jql + " ORDER BY status"
}

// ActiveSprintIssues returns the root issues of the project's currently active
// sprint(s). When openOnly is true, issues in a Done status category are
// excluded.
func (c *Client) ActiveSprintIssues(projectKey string, openOnly bool) ([]SprintIssue, error) {
	jql := activeSprintJQL(fmt.Sprintf("project = %q AND ", projectKey), openOnly)
	return c.searchIssues("/rest/api/2/search", jql, fmt.Sprintf("project %s", projectKey))
}

// BoardActiveSprintIssues returns the root issues of the given board's active
// sprint(s) via the Agile API. When openOnly is true, Done issues are excluded.
func (c *Client) BoardActiveSprintIssues(boardID int, openOnly bool) ([]SprintIssue, error) {
	jql := activeSprintJQL("", openOnly)
	path := fmt.Sprintf("/rest/agile/1.0/board/%d/issue", boardID)
	return c.searchIssues(path, jql, fmt.Sprintf("board %d", boardID))
}

// searchIssues runs a paginated JQL search against the given endpoint
// (either /rest/api/2/search or an Agile board issue endpoint) and maps the
// results to SprintIssue. scope is used only for error messages.
func (c *Client) searchIssues(path, jql, scope string) ([]SprintIssue, error) {
	var out []SprintIssue
	startAt := 0
	for {
		q := url.Values{}
		q.Set("jql", jql)
		q.Set("fields", "summary,status,assignee")
		q.Set("maxResults", "100")
		q.Set("startAt", strconv.Itoa(startAt))

		data, err := c.do("GET", path+"?"+q.Encode(), nil)
		if err != nil {
			return nil, fmt.Errorf("searching active sprint for %s: %w", scope, err)
		}

		var sr searchResponse
		if err := json.Unmarshal(data, &sr); err != nil {
			return nil, fmt.Errorf("parsing search results: %w", err)
		}

		for _, it := range sr.Issues {
			assignee := ""
			if it.Fields.Assignee != nil {
				assignee = it.Fields.Assignee.DisplayName
			}
			out = append(out, SprintIssue{
				Key:      it.Key,
				Summary:  it.Fields.Summary,
				Status:   it.Fields.Status.Name,
				Assignee: assignee,
			})
		}

		startAt += len(sr.Issues)
		if len(sr.Issues) == 0 || startAt >= sr.Total {
			break
		}
	}

	return out, nil
}

// AssignMe assigns the issue to the account behind the current token and returns
// that account (for display).
func (c *Client) AssignMe(issueKey string) (*User, error) {
	user, err := c.GetMyself()
	if err != nil {
		return nil, err
	}

	// Jira Cloud identifies users by accountId, Server/DC by name.
	var body map[string]any
	if user.AccountID != "" {
		body = map[string]any{"accountId": user.AccountID}
	} else {
		body = map[string]any{"name": user.Name}
	}

	path := fmt.Sprintf("/rest/api/2/issue/%s/assignee", issueKey)
	if _, err := c.do("PUT", path, body); err != nil {
		return nil, fmt.Errorf("assigning %s: %w", issueKey, err)
	}

	return user, nil
}
