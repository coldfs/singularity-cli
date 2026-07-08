package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"singularity-cli/internal/config"
	"singularity-cli/internal/jira"
	"singularity-cli/internal/jira/converter"
	"singularity-cli/internal/jira/viewer"
)

func newJiraCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "jira", Short: "Задачи Jira"}
	cmd.AddCommand(newJiraShowCmd(), newJiraStateCmd())
	return cmd
}

func jiraClientFromConfig() (*jira.Client, *config.Jira, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, nil, err
	}
	if cfg.Jira == nil || cfg.Jira.URL == "" || cfg.Jira.Token == "" {
		return nil, nil, errNotConfigured("jira")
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
			jc, sec, err := jiraClientFromConfig()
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
			jc, _, err := jiraClientFromConfig()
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
