package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"singularity-cli/internal/config"
	"singularity-cli/internal/jira"
	"singularity-cli/internal/jira/converter"
	"singularity-cli/internal/jira/exporter"
	"singularity-cli/internal/jira/viewer"
)

func newJiraCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "jira", Short: "Задачи Jira"}
	cmd.AddCommand(newJiraShowCmd(), newJiraStateCmd(), newJiraExportCmd(),
		newJiraStatusCmd(), newJiraSubtaskCmd(), newJiraAssignCmd(), newJiraSprintCmd())
	return cmd
}

func jiraClientFromConfig(cmd *cobra.Command) (*jira.Client, *config.Jira, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, nil, err
	}
	if cfg.Jira == nil || cfg.Jira.URL == "" || cfg.Jira.Token == "" {
		done, err := maybeInteractiveSetup(cmd, "jira")
		if err != nil {
			return nil, nil, err
		}
		if !done {
			return nil, nil, errNotConfigured("jira")
		}
		if cfg, err = loadConfig(); err != nil {
			return nil, nil, err
		}
	}
	return jira.NewClient(cfg.Jira.URL, cfg.Jira.Token), cfg.Jira, nil
}

type jiraCommentJSON struct {
	Author  string `json:"author"`
	Created string `json:"created"`
	BodyMD  string `json:"body_md"`
}

type jiraShowJSON struct {
	Key           string            `json:"key"`
	Summary       string            `json:"summary"`
	Status        string            `json:"status"`
	Parent        string            `json:"parent,omitempty"`
	DescriptionMD string            `json:"description_md"`
	Comments      []jiraCommentJSON `json:"comments"`
}

func newJiraShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <KEY>",
		Short: "Показать задачу целиком (Markdown)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			jc, sec, err := jiraClientFromConfig(cmd)
			if err != nil {
				return err
			}
			if !jsonOut {
				fields := viewer.Fields{
					AcceptanceCriteria: sec.Field("acceptance_criteria"),
					StepsToReproduce:   sec.Field("steps_to_reproduce"),
					ActualResult:       sec.Field("actual_result"),
					ExpectedResult:     sec.Field("expected_result"),
				}
				return viewer.Show(cmd.OutOrStdout(), jc, args[0], fields)
			}
			issue, err := jc.GetIssue(args[0])
			if err != nil {
				return err
			}
			comments, err := jc.GetComments(args[0])
			if err != nil {
				return err
			}
			out := jiraShowJSON{
				Key:           issue.Key,
				Summary:       issue.Fields.Summary,
				Status:        issue.Fields.Status.Name,
				DescriptionMD: converter.WikiToMarkdown(issue.Fields.Description),
				Comments:      []jiraCommentJSON{},
			}
			if issue.Fields.Parent != nil {
				out.Parent = issue.Fields.Parent.Key
			}
			for _, c := range comments {
				out.Comments = append(out.Comments, jiraCommentJSON{
					Author:  c.Author.DisplayName,
					Created: c.Created,
					BodyMD:  converter.WikiToMarkdown(c.Body),
				})
			}
			return printJSON(cmd, out)
		},
	}
}

type jiraSubtaskJSON struct {
	Key     string `json:"key"`
	Summary string `json:"summary"`
}

type jiraStateJSON struct {
	Key      string            `json:"key"`
	Status   string            `json:"status"`
	Parent   string            `json:"parent,omitempty"`
	Subtasks []jiraSubtaskJSON `json:"subtasks"`
}

func newJiraStateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "state <KEY>",
		Short: "Краткое состояние: статус, родитель, подзадачи",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			jc, _, err := jiraClientFromConfig(cmd)
			if err != nil {
				return err
			}
			issue, err := jc.GetIssue(args[0])
			if err != nil {
				return err
			}
			if jsonOut {
				out := jiraStateJSON{Key: issue.Key, Status: issue.Fields.Status.Name, Subtasks: []jiraSubtaskJSON{}}
				if issue.Fields.Parent != nil {
					out.Parent = issue.Fields.Parent.Key
				}
				for _, st := range issue.Fields.Subtasks {
					out.Subtasks = append(out.Subtasks, jiraSubtaskJSON{Key: st.Key, Summary: st.Fields.Summary})
				}
				return printJSON(cmd, out)
			}
			w := cmd.OutOrStdout()
			status := issue.Fields.Status.Name
			if status == "" {
				status = "-"
			}
			fmt.Fprintf(w, "Status: %s\n", status)
			parent := "-"
			if issue.Fields.Parent != nil && issue.Fields.Parent.Key != "" {
				parent = issue.Fields.Parent.Key
			}
			fmt.Fprintf(w, "Parent: %s\n", parent)
			if len(issue.Fields.Subtasks) == 0 {
				fmt.Fprintln(w, "Childs: -")
				return nil
			}
			fmt.Fprintln(w, "Childs:")
			for _, st := range issue.Fields.Subtasks {
				fmt.Fprintf(w, "  %s %s\n", st.Key, st.Fields.Summary)
			}
			return nil
		},
	}
}

func newJiraExportCmd() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "export <KEY>",
		Short: "Выгрузить задачу с подзадачами в дерево TASK.md",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			jc, _, err := jiraClientFromConfig(cmd)
			if err != nil {
				return err
			}
			// В --json-режиме stdout несёт только JSON-конверт; прогресс уходит в stderr.
			progressOut := cmd.OutOrStdout()
			if jsonOut {
				progressOut = cmd.ErrOrStderr()
			}
			if err := exporter.Export(progressOut, jc, args[0], dir); err != nil {
				return err
			}
			if jsonOut {
				return printJSON(cmd, map[string]string{"key": args[0], "dir": dir})
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Done!")
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "директория для экспорта")
	return cmd
}

func newJiraStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status <KEY> <Статус>",
		Short: "Перевести задачу в статус по имени",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			jc, _, err := jiraClientFromConfig(cmd)
			if err != nil {
				return err
			}
			if err := jc.SetStatus(args[0], args[1]); err != nil {
				return err
			}
			if jsonOut {
				return printJSON(cmd, map[string]string{"key": args[0], "status": args[1]})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s → %s\n", args[0], args[1])
			return nil
		},
	}
}

func newJiraSubtaskCmd() *cobra.Command {
	var desc string
	cmd := &cobra.Command{
		Use:   "subtask <PARENT> <Заголовок>",
		Short: "Создать подзадачу",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			jc, sec, err := jiraClientFromConfig(cmd)
			if err != nil {
				return err
			}
			projectKey := strings.SplitN(args[0], "-", 2)[0]
			newKey, err := jc.CreateSubtask(args[0], projectKey, sec.SubtaskType(), args[1], desc)
			if err != nil {
				return err
			}
			if jsonOut {
				return printJSON(cmd, map[string]string{"key": newKey})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Created %s\n", newKey)
			return nil
		},
	}
	cmd.Flags().StringVar(&desc, "desc", "", "описание подзадачи")
	return cmd
}

func newJiraAssignCmd() *cobra.Command {
	var me bool
	cmd := &cobra.Command{
		Use:   "assign <KEY> --me",
		Short: "Взять задачу на себя",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !me {
				return fmt.Errorf("поддерживается только --me")
			}
			jc, _, err := jiraClientFromConfig(cmd)
			if err != nil {
				return err
			}
			user, err := jc.AssignMe(args[0])
			if err != nil {
				return err
			}
			name := user.DisplayName
			if name == "" {
				name = user.Name
			}
			if jsonOut {
				return printJSON(cmd, map[string]string{"key": args[0], "assignee": name})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s assigned to %s\n", args[0], name)
			return nil
		},
	}
	cmd.Flags().BoolVar(&me, "me", false, "назначить на себя")
	return cmd
}

type sprintIssueJSON struct {
	Key      string `json:"key"`
	Summary  string `json:"summary"`
	Status   string `json:"status"`
	Assignee string `json:"assignee"`
}

func newJiraSprintCmd() *cobra.Command {
	var open bool
	var board int
	cmd := &cobra.Command{
		Use:   "sprint [PROJECT]",
		Short: "Задачи активного спринта проекта или доски",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if board == 0 && len(args) == 0 {
				return fmt.Errorf("укажи проект аргументом или доску через --board")
			}
			jc, _, err := jiraClientFromConfig(cmd)
			if err != nil {
				return err
			}
			var (
				issues []jira.SprintIssue
				scope  string
			)
			if board != 0 {
				issues, err = jc.BoardActiveSprintIssues(board, open)
				scope = fmt.Sprintf("board %d", board)
			} else {
				issues, err = jc.ActiveSprintIssues(args[0], open)
				scope = args[0]
			}
			if err != nil {
				return err
			}
			if jsonOut {
				out := struct {
					Scope  string            `json:"scope"`
					Open   bool              `json:"open"`
					Issues []sprintIssueJSON `json:"issues"`
				}{Scope: scope, Open: open, Issues: []sprintIssueJSON{}}
				for _, it := range issues {
					out.Issues = append(out.Issues, sprintIssueJSON{Key: it.Key, Summary: it.Summary, Status: it.Status, Assignee: it.Assignee})
				}
				return printJSON(cmd, out)
			}
			w := cmd.OutOrStdout()
			label := "активный спринт"
			if open {
				label = "активный спринт (незавершённые)"
			}
			fmt.Fprintf(w, "%s — %s: %d\n", scope, label, len(issues))
			for _, it := range issues {
				assignee := it.Assignee
				if assignee == "" {
					assignee = "-"
				}
				fmt.Fprintf(w, "%-16s %-16s %-22s %s\n", it.Key, "["+it.Status+"]", assignee, it.Summary)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&open, "open", false, "только незавершённые (statusCategory != Done)")
	cmd.Flags().IntVar(&board, "board", 0, "ID доски (Agile API)")
	return cmd
}
