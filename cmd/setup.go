package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"singularity-cli/internal/config"
)

type stdinReaderKey struct{}

// cmdStdin возвращает один общий bufio.Reader на команду: несколько
// setupX-вызовов подряд (например, в init) должны делить общий буфер над
// cmd.InOrStdin(), иначе байты, буферизованные, но не прочитанные первым
// bufio.Reader, теряются при создании следующего поверх того же источника.
// Reader хранится в контексте самой команды, а не в глобальной мапе.
func cmdStdin(cmd *cobra.Command) *bufio.Reader {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	if r, ok := ctx.Value(stdinReaderKey{}).(*bufio.Reader); ok {
		return r
	}
	r := bufio.NewReader(cmd.InOrStdin())
	cmd.SetContext(context.WithValue(ctx, stdinReaderKey{}, r))
	return r
}

// prompt печатает вопрос в stderr и читает строку из stdin команды.
// Пустой ввод возвращает def.
func prompt(cmd *cobra.Command, r *bufio.Reader, label, def string) (string, error) {
	if def != "" {
		fmt.Fprintf(cmd.ErrOrStderr(), "%s [%s]: ", label, def)
	} else {
		fmt.Fprintf(cmd.ErrOrStderr(), "%s: ", label)
	}
	line, err := r.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("ввод прерван: %w", err)
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return def, nil
	}
	return line, nil
}

// ensureScheme добавляет https:// к URL без схемы: пользователи вводят
// голый хост (jira.example.com), а клиенту нужен полный base URL.
func ensureScheme(url string) string {
	if url == "" || strings.Contains(url, "://") {
		return url
	}
	return "https://" + url
}

func setupJira(cmd *cobra.Command, cfg *config.Config) error {
	r := cmdStdin(cmd)
	prev := cfg.Jira
	if prev == nil {
		prev = &config.Jira{}
	}
	fmt.Fprintln(cmd.ErrOrStderr(), "— Jira —")
	url, err := prompt(cmd, r, "Jira URL (например https://jira.example.com)", prev.URL)
	if err != nil {
		return err
	}
	url = ensureScheme(url)
	token, err := prompt(cmd, r, "Jira token (PAT)", prev.Token)
	if err != nil {
		return err
	}
	cfg.Jira = &config.Jira{URL: url, Token: token, Fields: prev.Fields, SubtaskIssueType: prev.SubtaskIssueType}
	return nil
}

func setupMM(cmd *cobra.Command, cfg *config.Config) error {
	r := cmdStdin(cmd)
	prev := cfg.MM
	if prev == nil {
		prev = &config.MM{}
	}
	fmt.Fprintln(cmd.ErrOrStderr(), "— Mattermost —")
	token, err := prompt(cmd, r, "Mattermost bot token", prev.Token)
	if err != nil {
		return err
	}
	teamURL, err := prompt(cmd, r, "Адрес team для 'mm post <имя канала>' (опционально, например https://mm.example.com/myteam)", prev.TeamURL)
	if err != nil {
		return err
	}
	cfg.MM = &config.MM{Token: token, TeamURL: ensureScheme(teamURL)}
	return nil
}

func setupQA(cmd *cobra.Command, cfg *config.Config) error {
	r := cmdStdin(cmd)
	prev := cfg.QA
	if prev == nil {
		prev = &config.QA{}
	}
	fmt.Fprintln(cmd.ErrOrStderr(), "— QA-panel —")
	username, err := prompt(cmd, r, "QA-panel username", prev.Username)
	if err != nil {
		return err
	}
	password, err := prompt(cmd, r, "QA-panel password", prev.Password)
	if err != nil {
		return err
	}
	server, err := prompt(cmd, r, "Тестовый сервер по умолчанию", prev.DefaultServer)
	if err != nil {
		return err
	}
	baseURL := prev.BaseURL
	if baseURL == "" {
		baseURL = config.DefaultQABaseURL
	}
	cfg.QA = &config.QA{BaseURL: baseURL, Username: username, Password: password, DefaultServer: server}
	return nil
}

var setups = map[string]func(*cobra.Command, *config.Config) error{
	"jira": setupJira,
	"mm":   setupMM,
	"qa":   setupQA,
}

// maybeInteractiveSetup — ленивый сетап: если stdin — терминал, проводит
// настройку сервиса и сохраняет конфиг. Без TTY возвращает (false, nil),
// чтобы вызывающий вернул errNotConfigured (важно для агентов: никаких
// зависших промптов).
func maybeInteractiveSetup(cmd *cobra.Command, service string) (bool, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return false, nil
	}
	cfg, err := config.Load()
	if err != nil {
		return false, err
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "Сервис %s не настроен — настроим сейчас.\n", service)
	if err := setups[service](cmd, cfg); err != nil {
		return false, err
	}
	if err := config.Save(cfg); err != nil {
		return false, err
	}
	return true, nil
}
