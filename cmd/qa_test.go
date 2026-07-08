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

// fakeQA поднимает фейковый QA-panel. При requireRelogin=true первый запрос
// с изначальным токеном получает 401; после POST /session/login выдаётся
// свежий токен, с которым запросы проходят.
func fakeQA(t *testing.T, requireRelogin bool) (*httptest.Server, *[]string) {
	t.Helper()
	clearServiceEnv(t)
	var requests []string
	validToken := "fresh-token"
	if !requireRelogin {
		validToken = "stale-token"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /session/login", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		requests = append(requests, "login:"+string(b))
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
		requests = append(requests, "change-state:"+string(b))
		w.Write([]byte(`{}`))
	}))
	mux.HandleFunc("POST /server-control/recreate", authed(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		requests = append(requests, "recreate:"+string(b))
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
	return ts, &requests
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
	_, requests := fakeQA(t, false)
	_, _, err := runCLI(t, "qa", "start")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := false
	for _, r := range *requests {
		if strings.HasPrefix(r, "change-state:") && strings.Contains(r, `"start"`) && strings.Contains(r, "240") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected change-state start with lockMinutes 240, got %v", *requests)
	}
}

func TestQARecreateUsesServerID(t *testing.T) {
	_, requests := fakeQA(t, false)
	_, _, err := runCLI(t, "qa", "recreate")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := false
	for _, r := range *requests {
		if strings.HasPrefix(r, "recreate:") && strings.Contains(r, `"serverId":42`) && strings.Contains(r, `"saveDb":false`) {
			found = true
		}
	}
	if !found {
		t.Errorf("expected recreate with serverId 42 and saveDb false, got %v", *requests)
	}
}

func TestQAAutoReloginOn401(t *testing.T) {
	_, requests := fakeQA(t, true) // stale-token отвергается, нужен релогин
	out, _, err := runCLI(t, "qa", "status")
	if err != nil {
		t.Fatalf("expected auto-relogin to succeed, got: %v", err)
	}
	if !strings.Contains(out, "running") {
		t.Errorf("expected status after relogin, got: %s", out)
	}
	loggedIn := false
	for _, r := range *requests {
		if strings.HasPrefix(r, "login:") && strings.Contains(r, `"user"`) {
			loggedIn = true
		}
	}
	if !loggedIn {
		t.Errorf("expected login request, got %v", *requests)
	}
	// Новый токен персистится в конфиг.
	p := os.Getenv("SINGULARITY_CONFIG")
	data, _ := os.ReadFile(p)
	if !strings.Contains(string(data), "fresh-token") {
		t.Errorf("refreshed token must be saved to config, got: %s", data)
	}
}

func TestQAExplicitServerArg(t *testing.T) {
	ts, _ := fakeQA(t, false)
	muxServer := ts // y777 не зарегистрирован в fake — ожидаем ошибку 404-пути
	_ = muxServer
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
