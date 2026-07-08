package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

const jiraIssueFixture = `{
  "key": "PROJ-1",
  "fields": {
    "summary": "Починить логин",
    "description": "h1. Контекст\nВсё сломано",
    "status": {"name": "In Progress"},
    "parent": {"key": "PROJ-100"},
    "subtasks": [{"key": "PROJ-2", "fields": {"summary": "Подзадача раз"}}]
  }
}`

const jiraCommentsFixture = `{"comments": [
  {"author": {"displayName": "Сергей"}, "body": "*важно*", "created": "2026-07-08T10:00:00.000+0300"}
]}`

func fakeJira(t *testing.T) *httptest.Server {
	t.Helper()
	clearServiceEnv(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /rest/api/2/issue/PROJ-1/comment", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(jiraCommentsFixture))
	})
	mux.HandleFunc("GET /rest/api/2/issue/PROJ-1", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(jiraIssueFixture))
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	t.Setenv("SINGULARITY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("SINGULARITY_JIRA_URL", ts.URL)
	t.Setenv("SINGULARITY_JIRA_TOKEN", "test-token")
	return ts
}

func TestJiraShowHuman(t *testing.T) {
	fakeJira(t)
	out, _, err := runCLI(t, "jira", "show", "PROJ-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"Починить логин", "In Progress", "Сергей"} {
		if !strings.Contains(out, want) {
			t.Errorf("output must contain %q, got:\n%s", want, out)
		}
	}
}

func TestJiraShowJSON(t *testing.T) {
	fakeJira(t)
	out, _, err := runCLI(t, "--json", "jira", "show", "PROJ-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		Key           string `json:"key"`
		Summary       string `json:"summary"`
		Status        string `json:"status"`
		Parent        string `json:"parent"`
		DescriptionMD string `json:"description_md"`
		Comments      []struct {
			Author string `json:"author"`
			BodyMD string `json:"body_md"`
		} `json:"comments"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.Key != "PROJ-1" || got.Status != "In Progress" || got.Parent != "PROJ-100" {
		t.Errorf("wrong fields: %+v", got)
	}
	if !strings.Contains(got.DescriptionMD, "# Контекст") {
		t.Errorf("description must be converted to markdown, got %q", got.DescriptionMD)
	}
	if len(got.Comments) != 1 || got.Comments[0].Author != "Сергей" {
		t.Errorf("wrong comments: %+v", got.Comments)
	}
}

func TestJiraStateHuman(t *testing.T) {
	fakeJira(t)
	out, _, err := runCLI(t, "jira", "state", "PROJ-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"Status: In Progress", "Parent: PROJ-100", "PROJ-2"} {
		if !strings.Contains(out, want) {
			t.Errorf("output must contain %q, got:\n%s", want, out)
		}
	}
}

func TestJiraStateJSON(t *testing.T) {
	fakeJira(t)
	out, _, err := runCLI(t, "--json", "jira", "state", "PROJ-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		Key      string `json:"key"`
		Status   string `json:"status"`
		Subtasks []struct {
			Key string `json:"key"`
		} `json:"subtasks"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.Key != "PROJ-1" || len(got.Subtasks) != 1 || got.Subtasks[0].Key != "PROJ-2" {
		t.Errorf("wrong state json: %+v", got)
	}
}

func TestJiraNotConfigured(t *testing.T) {
	clearServiceEnv(t)
	t.Setenv("SINGULARITY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	_, _, err := runCLI(t, "jira", "show", "PROJ-1")
	if err == nil || !strings.Contains(err.Error(), "auth jira") {
		t.Errorf("expected not-configured error mentioning 'auth jira', got: %v", err)
	}
}
