package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singularity-cli/internal/config"
)

// qaFake — состояние фейкового QA-panel: записанные запросы и
// переопределяемый ответ списка джоб (jobsFn вызывается с номером
// обращения, начиная с 1 — для сценариев со сменой статуса).
type qaFake struct {
	requests []string
	jobsFn   func(call int) string
}

// fakeQA поднимает фейковый QA-panel. При requireRelogin=true первый запрос
// с изначальным токеном получает 401; после POST /session/login выдаётся
// свежий токен, с которым запросы проходят.
func fakeQA(t *testing.T, requireRelogin bool) *qaFake {
	t.Helper()
	clearServiceEnv(t)
	f := &qaFake{jobsFn: func(int) string {
		return `[
			{"projectName":"skyeng-avatar","status":"success","buildUrl":"https://ci.example.com/job/9","buildNumber":9,"parameters":{"BRANCH_NAME":"main"}},
			{"projectName":"skydeploy-gbrain","status":"in_process","buildUrl":"https://ci.example.com/job/8","buildNumber":8,"parameters":{"BRANCH_NAME":"FEAT-2"}}]`
	}}
	validToken := "fresh-token"
	if !requireRelogin {
		validToken = "stale-token"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /session/login", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.requests = append(f.requests, "login:"+string(b))
		w.Write([]byte(`{"token":"fresh-token"}`))
	})
	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+validToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET /server/y234", authed(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id":42,"status":"running","configuration":{"platformStatus":"ok"}}`))
	}))
	mux.HandleFunc("POST /server/y234/change-state", authed(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.requests = append(f.requests, "change-state:"+string(b))
		w.Write([]byte(`{}`))
	}))
	mux.HandleFunc("POST /server-control/recreate", authed(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.requests = append(f.requests, "recreate:"+string(b))
		w.Write([]byte(`{}`))
	}))
	mux.HandleFunc("GET /deploy/projects", authed(func(w http.ResponseWriter, r *http.Request) {
		f.requests = append(f.requests, "projects")
		w.Write([]byte(`{"projects":[
			{"id":610,"name":"avatar","skydeployId":"skyeng-avatar"},
			{"id":623,"name":"gbrain","skydeployId":"skydeploy-gbrain"}]}`))
	}))
	jobsCalls := 0
	mux.HandleFunc("GET /server/y234/jobs", authed(func(w http.ResponseWriter, r *http.Request) {
		jobsCalls++
		f.requests = append(f.requests, "jobs")
		w.Write([]byte(f.jobsFn(jobsCalls)))
	}))
	mux.HandleFunc("POST /job/run", authed(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.requests = append(f.requests, "job-run:"+string(b))
		if strings.Contains(string(b), `"branchName":"missing"`) {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"message":"ветка не найдена в репозитории"}`))
			return
		}
		w.Write([]byte(`{}`))
	}))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	p := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SINGULARITY_CONFIG", p)
	cfg := &config.Config{QA: &config.QA{
		BaseURL: ts.URL, Username: "user", Password: "pass",
		Token: "stale-token", DefaultServer: "y234",
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestQAStatusHuman(t *testing.T) {
	fakeQA(t, false)
	out, _, err := runCLI(t, "qa", "status")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"y234", "running", "ok"} {
		if !strings.Contains(out, want) {
			t.Errorf("output must contain %q, got:\n%s", want, out)
		}
	}
}

func TestQAStatusJSON(t *testing.T) {
	fakeQA(t, false)
	out, _, err := runCLI(t, "--json", "qa", "status")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		Server         string `json:"server"`
		ID             int    `json:"id"`
		Status         string `json:"status"`
		PlatformStatus string `json:"platform_status"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.Server != "y234" || got.ID != 42 || got.Status != "running" || got.PlatformStatus != "ok" {
		t.Errorf("wrong status json: %+v", got)
	}
}

func TestQAStartSendsLock(t *testing.T) {
	f := fakeQA(t, false)
	_, _, err := runCLI(t, "qa", "start")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := false
	for _, r := range f.requests {
		if strings.HasPrefix(r, "change-state:") && strings.Contains(r, `"start"`) && strings.Contains(r, "240") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected change-state start with lockMinutes 240, got %v", f.requests)
	}
}

func TestQARecreateUsesServerID(t *testing.T) {
	f := fakeQA(t, false)
	_, _, err := runCLI(t, "qa", "recreate")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := false
	for _, r := range f.requests {
		if strings.HasPrefix(r, "recreate:") && strings.Contains(r, `"serverId":42`) && strings.Contains(r, `"saveDb":false`) {
			found = true
		}
	}
	if !found {
		t.Errorf("expected recreate with serverId 42 and saveDb false, got %v", f.requests)
	}
}

func TestQAAutoReloginOn401(t *testing.T) {
	f := fakeQA(t, true) // stale-token отвергается, нужен релогин
	out, _, err := runCLI(t, "qa", "status")
	if err != nil {
		t.Fatalf("expected auto-relogin to succeed, got: %v", err)
	}
	if !strings.Contains(out, "running") {
		t.Errorf("expected status after relogin, got: %s", out)
	}
	loggedIn := false
	for _, r := range f.requests {
		if strings.HasPrefix(r, "login:") && strings.Contains(r, `"user"`) {
			loggedIn = true
		}
	}
	if !loggedIn {
		t.Errorf("expected login request, got %v", f.requests)
	}
	// Новый токен персистится в конфиг.
	p := os.Getenv("SINGULARITY_CONFIG")
	data, _ := os.ReadFile(p)
	if !strings.Contains(string(data), "fresh-token") {
		t.Errorf("refreshed token must be saved to config, got: %s", data)
	}
}

func TestQAExplicitServerArg(t *testing.T) {
	fakeQA(t, false) // y777 не зарегистрирован в fake — ожидаем ошибку 404-пути
	_, _, err := runCLI(t, "qa", "status", "y777")
	if err == nil {
		t.Fatal("unknown server must produce an error (fake has no y777 route)")
	}
	if !strings.Contains(fmt.Sprint(err), "y777") && !strings.Contains(fmt.Sprint(err), "404") {
		t.Logf("error text: %v (достаточно самого факта ошибки)", err)
	}
}

func TestQANotConfigured(t *testing.T) {
	clearServiceEnv(t)
	t.Setenv("SINGULARITY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	_, _, err := runCLI(t, "qa", "status")
	if err == nil || !strings.Contains(err.Error(), "auth qa") {
		t.Errorf("expected not-configured error, got: %v", err)
	}
}
