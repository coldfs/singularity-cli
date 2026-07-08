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
		Use:          "singularity-cli",
		Short:        "Единый CLI рабочего окружения: Jira, Mattermost, QA-panel",
		Long:         "Единый CLI рабочего окружения: Jira, Mattermost, QA-panel",
		SilenceUsage: true,
	}
	root.PersistentFlags().BoolVar(&jsonOut, "json", false, "машинный вывод (JSON)")
	// Set custom help template to show usage and flags
	root.SetHelpTemplate(`{{.Long}}

Usage:
  {{.UseLine}}{{if .HasLocalFlags}}

Flags:
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasInheritedFlags}}

Global Flags:
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}
`)
	return root
}

func Execute() int {
	if err := NewRootCmd().Execute(); err != nil {
		return 1
	}
	return 0
}
