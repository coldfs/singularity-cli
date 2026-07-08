package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeJiraFull поднимает фейковый Jira с write-эндпоинтами и записывает тела запросов.
func fakeJiraFull(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	clearServiceEnv(t)
	var bodies []string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /rest/api/2/issue/PROJ-1/comment", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(jiraCommentsFixture))
	})
	mux.HandleFunc("GET /rest/api/2/issue/PROJ-1/transitions", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"transitions":[{"id":"31","name":"In Review","to":{"name":"In Review"}}]}`))
	})
	mux.HandleFunc("POST /rest/api/2/issue/PROJ-1/transitions", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /rest/api/2/issue/", func(w http.ResponseWriter, r *http.Request) {
		// PROJ-1 и его подзадача PROJ-2 (для export)
		if strings.Contains(r.URL.Path, "PROJ-2") {
			w.Write([]byte(`{"key":"PROJ-2","fields":{"summary":"Подзадача раз","description":"","status":{"name":"Open"},"subtasks":[]}}`))
			return
		}
		w.Write([]byte(jiraIssueFixture))
	})
	mux.HandleFunc("POST /rest/api/2/issue", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		w.Write([]byte(`{"key":"PROJ-3"}`))
	})
	mux.HandleFunc("GET /rest/api/2/myself", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name":"sergey","displayName":"Сергей Иванов"}`))
	})
	mux.HandleFunc("PUT /rest/api/2/issue/PROJ-1/assignee", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /rest/api/2/search", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"startAt":0,"total":1,"issues":[{"key":"PROJ-1","fields":{"summary":"Починить логин","status":{"name":"In Progress"},"assignee":{"displayName":"Сергей Иванов"}}}]}`))
	})
	mux.HandleFunc("GET /rest/agile/1.0/board/5/issue", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"startAt":0,"total":1,"issues":[{"key":"PROJ-9","fields":{"summary":"С борды","status":{"name":"Open"},"assignee":null}}]}`))
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	t.Setenv("SINGULARITY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("SINGULARITY_JIRA_URL", ts.URL)
	t.Setenv("SINGULARITY_JIRA_TOKEN", "test-token")
	return ts, &bodies
}

func TestJiraStatus(t *testing.T) {
	_, bodies := fakeJiraFull(t)
	out, _, err := runCLI(t, "jira", "status", "PROJ-1", "In Review")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "PROJ-1") || !strings.Contains(out, "In Review") {
		t.Errorf("confirmation missing: %s", out)
	}
	if len(*bodies) == 0 || !strings.Contains((*bodies)[0], `"31"`) {
		t.Errorf("transition POST must reference id 31, got %v", *bodies)
	}
}

func TestJiraSubtaskJSON(t *testing.T) {
	_, bodies := fakeJiraFull(t)
	out, _, err := runCLI(t, "--json", "jira", "subtask", "PROJ-1", "Новая подзадача", "--desc", "детали")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Key != "PROJ-3" {
		t.Errorf("expected created key PROJ-3, got %s (err %v)", out, err)
	}
	if len(*bodies) == 0 || !strings.Contains((*bodies)[0], "Новая подзадача") {
		t.Errorf("create body must contain summary, got %v", *bodies)
	}
}

func TestJiraAssignRequiresMe(t *testing.T) {
	fakeJiraFull(t)
	_, _, err := runCLI(t, "jira", "assign", "PROJ-1")
	if err == nil {
		t.Fatal("assign without --me must fail")
	}
}

func TestJiraAssignMe(t *testing.T) {
	fakeJiraFull(t)
	out, _, err := runCLI(t, "jira", "assign", "PROJ-1", "--me")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "Сергей Иванов") {
		t.Errorf("expected assignee name in output: %s", out)
	}
}

func TestJiraSprintProjectJSON(t *testing.T) {
	fakeJiraFull(t)
	out, _, err := runCLI(t, "--json", "jira", "sprint", "PROJ", "--open")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		Scope  string `json:"scope"`
		Open   bool   `json:"open"`
		Issues []struct {
			Key string `json:"key"`
		} `json:"issues"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.Scope != "PROJ" || !got.Open || len(got.Issues) != 1 || got.Issues[0].Key != "PROJ-1" {
		t.Errorf("wrong sprint json: %+v", got)
	}
}

func TestJiraSprintBoard(t *testing.T) {
	fakeJiraFull(t)
	out, _, err := runCLI(t, "jira", "sprint", "--board", "5")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "PROJ-9") {
		t.Errorf("expected board issue in output: %s", out)
	}
}

func TestJiraSprintBoardJSON(t *testing.T) {
	fakeJiraFull(t)
	out, _, err := runCLI(t, "--json", "jira", "sprint", "--board", "5")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		Scope  string `json:"scope"`
		Open   bool   `json:"open"`
		Issues []struct {
			Key      string `json:"key"`
			Assignee string `json:"assignee"`
		} `json:"issues"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.Scope != "board 5" {
		t.Errorf("expected scope 'board 5', got %q", got.Scope)
	}
	if len(got.Issues) != 1 {
		t.Errorf("expected 1 issue, got %d", len(got.Issues))
	}
	if len(got.Issues) > 0 && got.Issues[0].Key != "PROJ-9" {
		t.Errorf("expected issue key PROJ-9, got %q", got.Issues[0].Key)
	}
	if !strings.Contains(out, `"assignee"`) {
		t.Errorf("raw JSON output must contain \"assignee\" key even when empty, got: %s", out)
	}
}

func TestJiraExport(t *testing.T) {
	fakeJiraFull(t)
	dir := t.TempDir()
	out, _, err := runCLI(t, "jira", "export", "PROJ-1", "--dir", dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "Done!") {
		t.Errorf("expected Done!, got %s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "PROJ-1", "TASK.md")); err != nil {
		t.Errorf("expected exported TASK.md: %v", err)
	}
}

// TestJiraExportJSONIsParseable — регрессия: в --json-режиме stdout должен
// нести только JSON-конверт, а строки прогресса ("Exported ...") уходят в stderr.
func TestJiraExportJSONIsParseable(t *testing.T) {
	fakeJiraFull(t)
	out, errOut, err := runCLI(t, "--json", "jira", "export", "PROJ-1", "--dir", t.TempDir())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		Key string `json:"key"`
		Dir string `json:"dir"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout must be pure, parseable JSON: %v\n%s", err, out)
	}
	if got.Key != "PROJ-1" {
		t.Errorf("expected key PROJ-1, got %+v", got)
	}
	if !strings.Contains(errOut, "Exported") {
		t.Errorf("expected progress rerouted to stderr, got: %s", errOut)
	}
}
