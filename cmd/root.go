package cmd

import (
	"github.com/spf13/cobra"
)

var jsonOut bool

// NewRootCmd собирает свежее дерево команд. Всегда новый экземпляр:
// pflag при регистрации флага записывает дефолт в связанную переменную,
// поэтому пакетные переменные флагов сбрасываются между вызовами (важно для тестов).
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "singularity-cli",
		Short: "Единый CLI рабочего окружения: Jira, Mattermost, QA-panel",
		// SilenceUsage включается только после успешного парсинга: ошибки
		// вызова (аргументы/флаги) печатают usage, runtime-ошибки — нет.
		PersistentPreRun: func(cmd *cobra.Command, _ []string) {
			cmd.SilenceUsage = true
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	root.PersistentFlags().BoolVar(&jsonOut, "json", false, "машинный вывод (JSON)")
	root.AddCommand(newJiraCmd())
	root.AddCommand(newMMCmd())
	root.AddCommand(newQACmd())
	root.AddCommand(newAuthCmd(), newInitCmd())
	return root
}

func Execute() int {
	if err := NewRootCmd().Execute(); err != nil {
		return 1
	}
	return 0
}
