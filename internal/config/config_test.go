package config

import (
	"os"
	"path/filepath"
	"testing"
)

func tempConfig(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SINGULARITY_CONFIG", p)
	return p
}

func TestPathDefaultsToDotConfigOnAllOSes(t *testing.T) {
	t.Setenv("SINGULARITY_CONFIG", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	p, err := Path()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := filepath.Join(home, ".config", "singularity-cli", "config.json")
	if p != want {
		t.Errorf("Path() = %q, want %q", p, want)
	}
}

func TestLoadMissingFileGivesEmptyConfig(t *testing.T) {
	tempConfig(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Jira != nil || cfg.MM != nil || cfg.QA != nil {
		t.Errorf("expected empty config, got %+v", cfg)
	}
}

func TestSaveLoadRoundtrip(t *testing.T) {
	p := tempConfig(t)
	in := &Config{
		Jira: &Jira{URL: "https://jira.example.com", Token: "jt", Fields: map[string]string{"acceptance_criteria": "customfield_1"}},
		MM:   &MM{Token: "mt", TeamURL: "https://mm.example.com/myteam"},
		QA:   &QA{BaseURL: DefaultQABaseURL, Username: "u", Password: "p", DefaultServer: "y234"},
	}
	if err := Save(in); err != nil {
		t.Fatalf("save: %v", err)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("expected 0600 perms, got %o", perm)
	}
	dirInfo, err := os.Stat(filepath.Dir(p))
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if dirPerm := dirInfo.Mode().Perm(); dirPerm != 0o700 {
		t.Errorf("expected 0700 dir perms, got %o", dirPerm)
	}
	out, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if out.Jira.URL != in.Jira.URL || out.Jira.Field("acceptance_criteria") != "customfield_1" ||
		out.MM.Token != "mt" || out.MM.TeamURL != "https://mm.example.com/myteam" || out.QA.DefaultServer != "y234" {
		t.Errorf("roundtrip mismatch: %+v", out)
	}
}

func TestJiraDefaults(t *testing.T) {
	j := &Jira{}
	if j.SubtaskType() != "Sub-task" {
		t.Errorf("default subtask type: got %q", j.SubtaskType())
	}
	if j.Field("nope") != "" {
		t.Errorf("missing field must be empty")
	}
}

func TestApplyEnvOverridesAndCreatesSections(t *testing.T) {
	tempConfig(t)
	t.Setenv("SINGULARITY_JIRA_URL", "https://env.jira")
	t.Setenv("SINGULARITY_JIRA_TOKEN", "envjt")
	t.Setenv("SINGULARITY_MM_TOKEN", "envmt")
	t.Setenv("SINGULARITY_MM_TEAM_URL", "https://env.mm/team")
	t.Setenv("SINGULARITY_QA_BASE_URL", "https://env.qa")
	t.Setenv("SINGULARITY_QA_USERNAME", "envu")
	t.Setenv("SINGULARITY_QA_PASSWORD", "envp")
	t.Setenv("SINGULARITY_QA_SERVER", "y777")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	cfg.ApplyEnv()
	if cfg.Jira == nil || cfg.Jira.URL != "https://env.jira" || cfg.Jira.Token != "envjt" {
		t.Errorf("jira env not applied: %+v", cfg.Jira)
	}
	if cfg.MM == nil || cfg.MM.Token != "envmt" || cfg.MM.TeamURL != "https://env.mm/team" {
		t.Errorf("mm env not applied: %+v", cfg.MM)
	}
	if cfg.QA == nil || cfg.QA.BaseURL != "https://env.qa" || cfg.QA.Username != "envu" || cfg.QA.DefaultServer != "y777" {
		t.Errorf("qa env not applied: %+v", cfg.QA)
	}
}

func TestSaveReenforcesPermissions(t *testing.T) {
	p := tempConfig(t)
	if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := Save(&Config{}); err != nil {
		t.Fatalf("save: %v", err)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("expected 0600 perms after save, got %o", perm)
	}
}
