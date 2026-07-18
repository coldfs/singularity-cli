package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singularity-cli/internal/config"
)

// runCLIWithStdin — как runCLI, но с подставленным stdin.
func runCLIWithStdin(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	root := NewRootCmd()
	var out, errOut bytes.Buffer
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), errOut.String(), err
}

func TestAuthJiraWritesConfig(t *testing.T) {
	clearServiceEnv(t)
	p := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SINGULARITY_CONFIG", p)
	_, _, err := runCLIWithStdin(t, "https://jira.example.com\nsecret-token\n", "auth", "jira")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Jira == nil || cfg.Jira.URL != "https://jira.example.com" || cfg.Jira.Token != "secret-token" {
		t.Errorf("jira config not saved: %+v", cfg.Jira)
	}
	info, _ := os.Stat(p)
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("config must be 0600, got %o", perm)
	}
}

func TestAuthMMWritesConfig(t *testing.T) {
	clearServiceEnv(t)
	t.Setenv("SINGULARITY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	_, _, err := runCLIWithStdin(t, "mm-bot-token\nmm.example.com/myteam\n", "auth", "mm")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, _ := config.Load()
	if cfg.MM == nil || cfg.MM.Token != "mm-bot-token" || cfg.MM.TeamURL != "https://mm.example.com/myteam" {
		t.Errorf("mm config not saved: %+v", cfg.MM)
	}
}

func TestAuthQAWritesConfig(t *testing.T) {
	clearServiceEnv(t)
	t.Setenv("SINGULARITY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	_, _, err := runCLIWithStdin(t, "user\npass\ny234\n", "auth", "qa")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, _ := config.Load()
	if cfg.QA == nil || cfg.QA.Username != "user" || cfg.QA.Password != "pass" || cfg.QA.DefaultServer != "y234" {
		t.Errorf("qa config not saved: %+v", cfg.QA)
	}
	if cfg.QA.BaseURL != config.DefaultQABaseURL {
		t.Errorf("qa base_url must default to %s, got %s", config.DefaultQABaseURL, cfg.QA.BaseURL)
	}
}

func TestAuthUnknownService(t *testing.T) {
	clearServiceEnv(t)
	t.Setenv("SINGULARITY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	_, _, err := runCLIWithStdin(t, "", "auth", "slack")
	if err == nil || !strings.Contains(err.Error(), "slack") {
		t.Errorf("unknown service must error, got: %v", err)
	}
}

func TestInitConfiguresAllServices(t *testing.T) {
	clearServiceEnv(t)
	t.Setenv("SINGULARITY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	stdin := "https://jira.example.com\njt\nmt\n\nqu\nqp\ny234\n"
	_, _, err := runCLIWithStdin(t, stdin, "init")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, _ := config.Load()
	if cfg.Jira == nil || cfg.MM == nil || cfg.QA == nil {
		t.Errorf("init must configure all sections: %+v", cfg)
	}
}

func TestAuthJiraAddsSchemeWhenMissing(t *testing.T) {
	clearServiceEnv(t)
	t.Setenv("SINGULARITY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	_, errOut, err := runCLIWithStdin(t, "jira.example.com\nsecret-token\n", "auth", "jira")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Jira == nil || cfg.Jira.URL != "https://jira.example.com" {
		t.Errorf("URL without scheme must get https:// prefix, got %+v", cfg.Jira)
	}
	if !strings.Contains(errOut, "https://") {
		t.Errorf("prompt must show an URL example with scheme, got: %s", errOut)
	}
}

func TestAuthJiraKeepsExplicitScheme(t *testing.T) {
	clearServiceEnv(t)
	t.Setenv("SINGULARITY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	_, _, err := runCLIWithStdin(t, "http://jira.internal:8080\ntok\n", "auth", "jira")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, _ := config.Load()
	if cfg.Jira == nil || cfg.Jira.URL != "http://jira.internal:8080" {
		t.Errorf("explicit scheme must be kept as-is, got %+v", cfg.Jira)
	}
}

func TestAuthPreservesOtherSections(t *testing.T) {
	clearServiceEnv(t)
	t.Setenv("SINGULARITY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	if err := config.Save(&config.Config{MM: &config.MM{Token: "keep-me"}}); err != nil {
		t.Fatal(err)
	}
	_, _, err := runCLIWithStdin(t, "https://j\njt\n", "auth", "jira")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, _ := config.Load()
	if cfg.MM == nil || cfg.MM.Token != "keep-me" {
		t.Errorf("auth jira must not touch mm section: %+v", cfg.MM)
	}
}
