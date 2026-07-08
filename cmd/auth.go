package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"singularity-cli/internal/config"
)

func newAuthCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "auth <jira|mm|qa>",
		Short: "Настроить аутентификацию сервиса",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			setup, ok := setups[args[0]]
			if !ok {
				return fmt.Errorf("неизвестный сервис %q (доступны: jira, mm, qa)", args[0])
			}
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			if err := setup(cmd, cfg); err != nil {
				return err
			}
			if err := config.Save(cfg); err != nil {
				return err
			}
			p, _ := config.Path()
			fmt.Fprintf(cmd.ErrOrStderr(), "Сервис %s настроен (%s)\n", args[0], p)
			return nil
		},
	}
}

func newInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Настроить все сервисы разом",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			for _, service := range []string{"jira", "mm", "qa"} {
				if err := setups[service](cmd, cfg); err != nil {
					return err
				}
			}
			if err := config.Save(cfg); err != nil {
				return err
			}
			p, _ := config.Path()
			fmt.Fprintf(cmd.ErrOrStderr(), "Все сервисы настроены (%s)\n", p)
			return nil
		},
	}
}
