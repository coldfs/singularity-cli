package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"singularity-cli/internal/config"
	"singularity-cli/internal/qa"
)

func newQACmd() *cobra.Command {
	cmd := &cobra.Command{Use: "qa", Short: "Тестовые серверы QA-panel"}
	cmd.AddCommand(newQAStatusCmd(), newQAStartCmd(), newQAStopCmd(), newQARecreateCmd())
	return cmd
}

// qaClientFromConfig возвращает клиент и имя Тестового сервера
// (аргумент команды приоритетнее default_server из конфига).
func qaClientFromConfig(cmd *cobra.Command, args []string) (*qa.Client, string, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, "", err
	}
	sec := cfg.QA
	if sec == nil || sec.Username == "" || sec.Password == "" {
		done, err := maybeInteractiveSetup(cmd, "qa")
		if err != nil {
			return nil, "", err
		}
		if !done {
			return nil, "", errNotConfigured("qa")
		}
		if cfg, err = loadConfig(); err != nil {
			return nil, "", err
		}
		sec = cfg.QA
	}
	baseURL := sec.BaseURL
	if baseURL == "" {
		baseURL = config.DefaultQABaseURL
	}
	server := sec.DefaultServer
	if len(args) > 0 {
		server = args[0]
	}
	if server == "" {
		return nil, "", fmt.Errorf("укажи Тестовый сервер аргументом или default_server в конфиге")
	}
	// Персист свежего токена: читаем файл заново (без env), чтобы
	// env-значения не утекли на диск.
	onToken := func(token string) {
		fileCfg, err := config.Load()
		if err != nil || fileCfg.QA == nil {
			return
		}
		fileCfg.QA.Token = token
		_ = config.Save(fileCfg)
	}
	return qa.NewClient(baseURL, sec.Username, sec.Password, sec.Token, onToken), server, nil
}

func newQAStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status [server]",
		Short: "Состояние Тестового сервера",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, server, err := qaClientFromConfig(cmd, args)
			if err != nil {
				return err
			}
			st, err := c.ServerStatus(server)
			if err != nil {
				return err
			}
			if jsonOut {
				return printJSON(cmd, map[string]any{
					"server":          server,
					"id":              st.ID,
					"status":          st.Status,
					"platform_status": st.Configuration.PlatformStatus,
				})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s: %s (platform: %s)\n", server, st.Status, st.Configuration.PlatformStatus)
			return nil
		},
	}
}

func qaActionCmd(use, short, action string, run func(c *qa.Client, server string) error, confirm string) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, server, err := qaClientFromConfig(cmd, args)
			if err != nil {
				return err
			}
			if err := run(c, server); err != nil {
				return err
			}
			if jsonOut {
				return printJSON(cmd, map[string]string{"server": server, "action": action})
			}
			fmt.Fprintf(cmd.OutOrStdout(), confirm+"\n", server)
			return nil
		},
	}
}

func newQAStartCmd() *cobra.Command {
	return qaActionCmd("start [server]", "Запустить Тестовый сервер (лок 240 мин)", "start",
		func(c *qa.Client, server string) error { return c.Start(server) },
		"%s: старт запрошен")
}

func newQAStopCmd() *cobra.Command {
	return qaActionCmd("stop [server]", "Остановить Тестовый сервер", "stop",
		func(c *qa.Client, server string) error { return c.Stop(server) },
		"%s: остановка запрошена")
}

func newQARecreateCmd() *cobra.Command {
	return qaActionCmd("recreate [server]", "Пересоздать Тестовый сервер (без сохранения БД)", "recreate",
		func(c *qa.Client, server string) error {
			st, err := c.ServerStatus(server)
			if err != nil {
				return err
			}
			return c.Recreate(st.ID)
		},
		"%s: пересоздание запущено")
}
