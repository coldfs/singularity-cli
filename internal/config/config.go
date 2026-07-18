// Package config хранит единый конфиг singularity-cli: секции по сервисам,
// файл 0600, env-переменные перекрывают файл (ADR-0003).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const DefaultQABaseURL = "https://qa-panel.skyeng.link/api/v1"

type Jira struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	// Fields: логическое имя → ID кастомного поля Jira (для show).
	// Распознаются: acceptance_criteria, steps_to_reproduce, actual_result, expected_result.
	Fields           map[string]string `json:"fields,omitempty"`
	SubtaskIssueType string            `json:"subtask_issue_type,omitempty"`
}

func (j *Jira) SubtaskType() string {
	if j.SubtaskIssueType == "" {
		return "Sub-task"
	}
	return j.SubtaskIssueType
}

func (j *Jira) Field(name string) string {
	if j.Fields == nil {
		return ""
	}
	return j.Fields[name]
}

type MM struct {
	Token string `json:"token"`
	// TeamURL — дефолтный Адрес team (сервер + имя team,
	// например https://mm.example.com/myteam) для голых имён каналов.
	TeamURL string `json:"team_url,omitempty"`
}

type QA struct {
	BaseURL  string `json:"base_url"`
	Username string `json:"username"`
	Password string `json:"password"`
	// Token — кэш сессионного токена; обновляется при авто-релогине.
	Token         string `json:"token,omitempty"`
	DefaultServer string `json:"default_server"`
}

type Config struct {
	Jira *Jira `json:"jira,omitempty"`
	MM   *MM   `json:"mm,omitempty"`
	QA   *QA   `json:"qa,omitempty"`
}

func Path() (string, error) {
	if p := os.Getenv("SINGULARITY_CONFIG"); p != "" {
		return p, nil
	}
	// Осознанно ~/.config на всех ОС (включая macOS, где os.UserConfigDir
	// вернул бы ~/Library/Application Support): единый предсказуемый путь.
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("не удалось определить домашнюю директорию: %w", err)
	}
	return filepath.Join(home, ".config", "singularity-cli", "config.json"), nil
}

func Load() (*Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("повреждённый конфиг %s: %w", p, err)
	}
	return &cfg, nil
}

func Save(cfg *Config) error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if err := os.Chmod(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(p, 0o600)
}

func (c *Config) ensureJira() *Jira {
	if c.Jira == nil {
		c.Jira = &Jira{}
	}
	return c.Jira
}

func (c *Config) ensureMM() *MM {
	if c.MM == nil {
		c.MM = &MM{}
	}
	return c.MM
}

func (c *Config) ensureQA() *QA {
	if c.QA == nil {
		c.QA = &QA{}
	}
	return c.QA
}

// ApplyEnv накладывает env-переменные поверх значений из файла.
// Вызывается при чтении конфига командами; Save после ApplyEnv не делать —
// env-значения не должны попадать в файл.
func (c *Config) ApplyEnv() {
	if v := os.Getenv("SINGULARITY_JIRA_URL"); v != "" {
		c.ensureJira().URL = v
	}
	if v := os.Getenv("SINGULARITY_JIRA_TOKEN"); v != "" {
		c.ensureJira().Token = v
	}
	if v := os.Getenv("SINGULARITY_MM_TOKEN"); v != "" {
		c.ensureMM().Token = v
	}
	if v := os.Getenv("SINGULARITY_MM_TEAM_URL"); v != "" {
		c.ensureMM().TeamURL = v
	}
	if v := os.Getenv("SINGULARITY_QA_BASE_URL"); v != "" {
		c.ensureQA().BaseURL = v
	}
	if v := os.Getenv("SINGULARITY_QA_USERNAME"); v != "" {
		c.ensureQA().Username = v
	}
	if v := os.Getenv("SINGULARITY_QA_PASSWORD"); v != "" {
		c.ensureQA().Password = v
	}
	if v := os.Getenv("SINGULARITY_QA_SERVER"); v != "" {
		c.ensureQA().DefaultServer = v
	}
}
