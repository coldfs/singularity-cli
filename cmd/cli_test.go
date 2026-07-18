package cmd

import (
	"bytes"
	"strings"
	"testing"
)

// runCLI — единственный тестовый шов: собирает свежее дерево команд,
// прогоняет его с args и возвращает stdout/stderr/ошибку.
func runCLI(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	root := NewRootCmd()
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), errOut.String(), err
}

// clearServiceEnv изолирует тест от SINGULARITY_*-переменных внешнего окружения.
func clearServiceEnv(t *testing.T) {
	t.Helper()
	for _, v := range []string{
		"SINGULARITY_JIRA_URL", "SINGULARITY_JIRA_TOKEN", "SINGULARITY_MM_TOKEN",
		"SINGULARITY_MM_TEAM_URL",
		"SINGULARITY_QA_BASE_URL", "SINGULARITY_QA_USERNAME", "SINGULARITY_QA_PASSWORD",
		"SINGULARITY_QA_SERVER",
	} {
		t.Setenv(v, "")
	}
}

func TestRootHelp(t *testing.T) {
	out, _, err := runCLI(t, "--help")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "singularity-cli") {
		t.Errorf("help must mention binary name, got:\n%s", out)
	}
	if !strings.Contains(out, "--json") {
		t.Errorf("help must mention --json flag, got:\n%s", out)
	}
}
