package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"singularity-cli/internal/config"
	"singularity-cli/internal/qa"
)

func newQACmd() *cobra.Command {
	cmd := &cobra.Command{Use: "qa", Short: "Тестовые серверы QA-panel"}
	cmd.AddCommand(newQAStatusCmd(), newQAStartCmd(), newQAStopCmd(), newQARecreateCmd(), newQAProjectsCmd(), newQAJobsCmd(), newQADeployCmd())
	return cmd
}

// qaClient возвращает клиент QA-panel (без привязки к Тестовому серверу).
func qaClient(cmd *cobra.Command) (*qa.Client, *config.QA, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, nil, err
	}
	sec := cfg.QA
	if sec == nil || sec.Username == "" || sec.Password == "" {
		done, err := maybeInteractiveSetup(cmd, "qa")
		if err != nil {
			return nil, nil, err
		}
		if !done {
			return nil, nil, errNotConfigured("qa")
		}
		if cfg, err = loadConfig(); err != nil {
			return nil, nil, err
		}
		sec = cfg.QA
	}
	baseURL := sec.BaseURL
	if baseURL == "" {
		baseURL = config.DefaultQABaseURL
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
	return qa.NewClient(baseURL, sec.Username, sec.Password, sec.Token, onToken), sec, nil
}

// qaClientFromConfig возвращает клиент и имя Тестового сервера
// (аргумент команды приоритетнее default_server из конфига).
func qaClientFromConfig(cmd *cobra.Command, args []string) (*qa.Client, string, error) {
	c, sec, err := qaClient(cmd)
	if err != nil {
		return nil, "", err
	}
	server := sec.DefaultServer
	if len(args) > 0 {
		server = args[0]
	}
	if server == "" {
		return nil, "", fmt.Errorf("укажи Тестовый сервер аргументом или default_server в конфиге")
	}
	return c, server, nil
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

func newQAProjectsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "projects [запрос]",
		Short: "Проекты деплоя (фильтр по подстроке имени)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := qaClient(cmd)
			if err != nil {
				return err
			}
			projects, err := c.Projects()
			if err != nil {
				return err
			}
			if len(args) > 0 {
				q := strings.ToLower(args[0])
				filtered := projects[:0]
				for _, p := range projects {
					if strings.Contains(strings.ToLower(p.Name), q) || strings.Contains(strings.ToLower(p.SkydeployID), q) {
						filtered = append(filtered, p)
					}
				}
				projects = filtered
			}
			if jsonOut {
				out := make([]map[string]any, 0, len(projects))
				for _, p := range projects {
					out = append(out, map[string]any{"id": p.ID, "name": p.Name, "skydeploy_id": p.SkydeployID})
				}
				return printJSON(cmd, out)
			}
			for _, p := range projects {
				fmt.Fprintf(cmd.OutOrStdout(), "%d\t%s\t%s\n", p.ID, p.Name, p.SkydeployID)
			}
			return nil
		},
	}
}

// Интервалы поиска свежей джобы и ожидания её завершения (--wait).
const (
	deployFindAttempts = 12
	deployFindDelay    = 5 * time.Second
	deployWaitInterval = 30 * time.Second
	deployWaitTimeout  = 30 * time.Minute
)

func newQADeployCmd() *cobra.Command {
	var envName string
	var noDebug, wait bool
	cmd := &cobra.Command{
		Use:   "deploy <project> <branch> [server]",
		Short: "Задеплоить ветку Проекта деплоя на Тестовый сервер",
		Long: "Запускает деплой ветки на Тестовый сервер через QA-panel и печатает buildUrl джобы.\n" +
			"Проект указывается именем (name/skydeployId, см. qa projects) или числовым id.\n\n" +
			"Внимание: ночью (~23:24 UTC) QA-panel автоматически перекатывает master поверх задеплоенной ветки.",
		Args: cobra.RangeArgs(2, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, server, err := qaClientFromConfig(cmd, args[2:])
			if err != nil {
				return err
			}
			projects, err := c.Projects()
			if err != nil {
				return err
			}
			project, err := qa.ResolveProject(projects, args[0])
			if err != nil {
				return err
			}
			branch := args[1]
			st, err := c.ServerStatus(server)
			if err != nil {
				return err
			}
			if err := c.RunJob(st.ID, project.ID, branch, envName, !noDebug); err != nil {
				return err
			}
			job, err := c.FindJob(server, project.JobName(), branch, deployFindAttempts, deployFindDelay)
			if err != nil {
				return err
			}
			status := job.Status
			if wait {
				fmt.Fprintf(cmd.ErrOrStderr(), "джоба: %s\n", job.BuildURL)
				status, err = c.WaitJob(server, job.BuildURL, deployWaitInterval, deployWaitTimeout,
					func(s string) { fmt.Fprintf(cmd.ErrOrStderr(), "статус: %s\n", s) })
				if err != nil {
					return err
				}
			}
			if jsonOut {
				if err := printJSON(cmd, map[string]any{
					"server": server, "project": project.JobName(), "branch": branch,
					"build_url": job.BuildURL, "status": status,
				}); err != nil {
					return err
				}
			} else {
				verdict := "запущен, статус " + status
				if wait {
					verdict = status
				}
				fmt.Fprintf(cmd.OutOrStdout(), "деплой %s: %s (%s) → %s\n%s\n",
					verdict, project.JobName(), branch, server, job.BuildURL)
			}
			if wait && status != "success" {
				return fmt.Errorf("деплой завершился со статусом %s: %s", status, job.BuildURL)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&envName, "env", "dev", "PROJECT_APP_ENV джобы")
	cmd.Flags().BoolVar(&noDebug, "no-debug", false, "собрать без debug-режима (APP_DEBUG=false)")
	cmd.Flags().BoolVar(&wait, "wait", false, "ждать завершения джобы (опрос каждые 30с, таймаут 30 мин)")
	return cmd
}

func newQAJobsCmd() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "jobs [server]",
		Short: "Джобы деплоя Тестового сервера (свежие первыми)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, server, err := qaClientFromConfig(cmd, args)
			if err != nil {
				return err
			}
			jobs, err := c.Jobs(server)
			if err != nil {
				return err
			}
			if limit > 0 && len(jobs) > limit {
				jobs = jobs[:limit]
			}
			if jsonOut {
				out := make([]map[string]any, 0, len(jobs))
				for _, j := range jobs {
					out = append(out, map[string]any{
						"project": j.ProjectName, "branch": j.Branch(),
						"status": j.Status, "build_url": j.BuildURL, "build_number": j.BuildNumber,
					})
				}
				return printJSON(cmd, out)
			}
			for _, j := range jobs {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\t%s\n", j.Status, j.ProjectName, j.Branch(), j.BuildURL)
			}
			return nil
		},
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 10, "сколько джоб показать")
	return cmd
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
