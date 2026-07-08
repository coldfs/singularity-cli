package exporter

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"singularity-cli/internal/jira"
	"singularity-cli/internal/jira/converter"
	"strings"
	"time"
)

func Export(w io.Writer, client *jira.Client, issueKey string, baseDir string) error {
	issue, err := client.GetIssue(issueKey)
	if err != nil {
		return fmt.Errorf("getting issue: %w", err)
	}

	comments, err := client.GetComments(issueKey)
	if err != nil {
		return fmt.Errorf("getting comments: %w", err)
	}

	issueDir := filepath.Join(baseDir, issueKey)
	if err := os.MkdirAll(issueDir, 0755); err != nil {
		return fmt.Errorf("creating directory %s: %w", issueDir, err)
	}

	taskMD := buildTaskMD(issue, comments)
	taskPath := filepath.Join(issueDir, "TASK.md")
	if err := os.WriteFile(taskPath, []byte(taskMD), 0644); err != nil {
		return fmt.Errorf("writing %s: %w", taskPath, err)
	}

	fmt.Fprintf(w, "Exported %s -> %s\n", issueKey, taskPath)

	if len(issue.Fields.Subtasks) > 0 {
		subtasksDir := filepath.Join(issueDir, "SUBTASKS")
		for _, sub := range issue.Fields.Subtasks {
			if err := Export(w, client, sub.Key, subtasksDir); err != nil {
				return fmt.Errorf("exporting subtask %s: %w", sub.Key, err)
			}

			subtaskFile := filepath.Join("SUBTASKS", sub.Key, "TASK.md")
			line := fmt.Sprintf("- [%s](%s)\n", sub.Key, subtaskFile)
			f, err := os.OpenFile(taskPath, os.O_APPEND|os.O_WRONLY, 0644)
			if err != nil {
				return fmt.Errorf("appending subtask link to %s: %w", taskPath, err)
			}
			_, err = f.WriteString(line)
			f.Close()
			if err != nil {
				return fmt.Errorf("writing subtask link: %w", err)
			}
		}
	}

	return nil
}

func buildTaskMD(issue *jira.Issue, comments []jira.Comment) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("# %s: %s\n\n", issue.Key, issue.Fields.Summary))

	sb.WriteString("## Description\n\n")
	description := converter.WikiToMarkdown(issue.Fields.Description)
	if description == "" {
		description = "_No description_"
	}
	sb.WriteString(description)
	sb.WriteString("\n")

	if len(comments) > 0 {
		sb.WriteString("\n## Comments\n")
		for _, c := range comments {
			date := formatDate(c.Created)
			sb.WriteString(fmt.Sprintf("\n### %s (%s)\n\n", c.Author.DisplayName, date))
			sb.WriteString(converter.WikiToMarkdown(c.Body))
			sb.WriteString("\n")
		}
	}

	sb.WriteString("\n## Subtasks\n\n")

	return sb.String()
}

func formatDate(jiraDate string) string {
	t, err := time.Parse("2006-01-02T15:04:05.000-0700", jiraDate)
	if err != nil {
		return jiraDate
	}
	return t.Format("2006-01-02 15:04")
}
