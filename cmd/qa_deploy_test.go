package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestQAProjectsListsAll(t *testing.T) {
	fakeQA(t, false)
	out, _, err := runCLI(t, "qa", "projects")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"610", "avatar", "skyeng-avatar", "623", "gbrain"} {
		if !strings.Contains(out, want) {
			t.Errorf("output must contain %q, got:\n%s", want, out)
		}
	}
}

func TestQAProjectsFilterBySubstring(t *testing.T) {
	fakeQA(t, false)
	out, _, err := runCLI(t, "qa", "projects", "GBRA")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "gbrain") {
		t.Errorf("filtered output must contain gbrain, got:\n%s", out)
	}
	if strings.Contains(out, "avatar") {
		t.Errorf("filtered output must not contain avatar, got:\n%s", out)
	}
}

func TestQAJobsListsJobs(t *testing.T) {
	fakeQA(t, false)
	out, _, err := runCLI(t, "qa", "jobs")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{
		"success", "skyeng-avatar", "main", "https://ci.example.com/job/9",
		"in_process", "skydeploy-gbrain", "FEAT-2",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output must contain %q, got:\n%s", want, out)
		}
	}
}

func TestQAJobsLimit(t *testing.T) {
	fakeQA(t, false)
	out, _, err := runCLI(t, "qa", "jobs", "-n", "1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "skyeng-avatar") {
		t.Errorf("first (newest) job must be shown, got:\n%s", out)
	}
	if strings.Contains(out, "skydeploy-gbrain") {
		t.Errorf("limit 1 must hide the second job, got:\n%s", out)
	}
}

func TestQAJobsJSON(t *testing.T) {
	fakeQA(t, false)
	out, _, err := runCLI(t, "--json", "qa", "jobs")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got []struct {
		Project  string `json:"project"`
		Branch   string `json:"branch"`
		Status   string `json:"status"`
		BuildURL string `json:"build_url"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if len(got) != 2 || got[0].Project != "skyeng-avatar" || got[0].Branch != "main" || got[0].BuildURL != "https://ci.example.com/job/9" {
		t.Errorf("wrong jobs json: %+v", got)
	}
}

// deployJobs — ответ списка джоб, в котором свежезапущенная джоба
// avatar/FEAT-1 уже видна (FindJob находит её с первой попытки).
const deployJobs = `[
	{"projectName":"skyeng-avatar","status":"queued","buildUrl":"https://ci.example.com/job/10","buildNumber":10,"parameters":{"BRANCH_NAME":"FEAT-1"}},
	{"projectName":"skyeng-avatar","status":"success","buildUrl":"https://ci.example.com/job/9","buildNumber":9,"parameters":{"BRANCH_NAME":"main"}}]`

func TestQADeployByName(t *testing.T) {
	f := fakeQA(t, false)
	f.jobsFn = func(int) string { return deployJobs }
	out, _, err := runCLI(t, "qa", "deploy", "avatar", "FEAT-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := false
	for _, r := range f.requests {
		if strings.HasPrefix(r, "job-run:") {
			found = true
			for _, want := range []string{`"project":610`, `"serverId":42`, `"branchName":"FEAT-1"`, `"envName":"dev"`, `"debug":true`} {
				if !strings.Contains(r, want) {
					t.Errorf("job-run body must contain %s, got %s", want, r)
				}
			}
		}
	}
	if !found {
		t.Fatalf("expected job-run request, got %v", f.requests)
	}
	if !strings.Contains(out, "https://ci.example.com/job/10") {
		t.Errorf("output must contain buildUrl of the new job, got:\n%s", out)
	}
}

func TestQADeployByID(t *testing.T) {
	f := fakeQA(t, false)
	f.jobsFn = func(int) string { return deployJobs }
	_, _, err := runCLI(t, "qa", "deploy", "610", "FEAT-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := false
	for _, r := range f.requests {
		if strings.HasPrefix(r, "job-run:") && strings.Contains(r, `"project":610`) {
			found = true
		}
	}
	if !found {
		t.Errorf("expected job-run with project 610, got %v", f.requests)
	}
}

func TestQADeployEnvAndDebugFlags(t *testing.T) {
	f := fakeQA(t, false)
	f.jobsFn = func(int) string { return deployJobs }
	_, _, err := runCLI(t, "qa", "deploy", "avatar", "FEAT-1", "--env", "prod", "--no-debug")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := false
	for _, r := range f.requests {
		if strings.HasPrefix(r, "job-run:") && strings.Contains(r, `"envName":"prod"`) && strings.Contains(r, `"debug":false`) {
			found = true
		}
	}
	if !found {
		t.Errorf("expected job-run with envName prod and debug false, got %v", f.requests)
	}
}

func TestQADeployUnknownProject(t *testing.T) {
	f := fakeQA(t, false)
	_, _, err := runCLI(t, "qa", "deploy", "nosuch", "FEAT-1")
	if err == nil || !strings.Contains(err.Error(), "не найден") {
		t.Fatalf("expected project-not-found error, got: %v", err)
	}
	for _, r := range f.requests {
		if strings.HasPrefix(r, "job-run:") {
			t.Errorf("no deploy must be triggered for unknown project, got %v", f.requests)
		}
	}
}

func TestQADeployJSON(t *testing.T) {
	f := fakeQA(t, false)
	f.jobsFn = func(int) string { return deployJobs }
	out, _, err := runCLI(t, "--json", "qa", "deploy", "avatar", "FEAT-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		Server   string `json:"server"`
		Project  string `json:"project"`
		Branch   string `json:"branch"`
		BuildURL string `json:"build_url"`
		Status   string `json:"status"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.Server != "y234" || got.Project != "skyeng-avatar" || got.Branch != "FEAT-1" ||
		got.BuildURL != "https://ci.example.com/job/10" || got.Status != "queued" {
		t.Errorf("wrong deploy json: %+v", got)
	}
}

// waitJobs отдаёт джобу queued на первом опросе (его съедает поиск
// свежей джобы) и finalStatus — на последующих (их читает --wait).
func waitJobs(finalStatus string) func(int) string {
	return func(call int) string {
		status := "queued"
		if call >= 2 {
			status = finalStatus
		}
		return `[{"projectName":"skyeng-avatar","status":"` + status + `","buildUrl":"https://ci.example.com/job/10","buildNumber":10,"parameters":{"BRANCH_NAME":"FEAT-1"}}]`
	}
}

func TestQADeployWaitSuccess(t *testing.T) {
	f := fakeQA(t, false)
	f.jobsFn = waitJobs("success")
	out, errOut, err := runCLI(t, "qa", "deploy", "avatar", "FEAT-1", "--wait")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "success") {
		t.Errorf("output must report final status, got:\n%s", out)
	}
	if !strings.Contains(errOut, "queued") && !strings.Contains(errOut, "success") {
		t.Errorf("progress must go to stderr, got:\n%s", errOut)
	}
}

func TestQADeployWaitFailure(t *testing.T) {
	f := fakeQA(t, false)
	f.jobsFn = waitJobs("failed")
	_, _, err := runCLI(t, "qa", "deploy", "avatar", "FEAT-1", "--wait")
	if err == nil || !strings.Contains(err.Error(), "failed") {
		t.Fatalf("failed deploy must return an error with status, got: %v", err)
	}
}

func TestQADeployErrorShowsAPIMessage(t *testing.T) {
	fakeQA(t, false)
	_, _, err := runCLI(t, "qa", "deploy", "avatar", "missing")
	if err == nil || !strings.Contains(err.Error(), "ветка не найдена в репозитории") {
		t.Fatalf("error must surface API message, got: %v", err)
	}
}

func TestQAProjectsJSON(t *testing.T) {
	fakeQA(t, false)
	out, _, err := runCLI(t, "--json", "qa", "projects")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got []struct {
		ID          int    `json:"id"`
		Name        string `json:"name"`
		SkydeployID string `json:"skydeploy_id"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if len(got) != 2 || got[0].ID != 610 || got[0].SkydeployID != "skyeng-avatar" {
		t.Errorf("wrong projects json: %+v", got)
	}
}
