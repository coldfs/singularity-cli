package viewer

import (
	"fmt"
	"io"
	"singularity-cli/internal/jira/converter"
	"singularity-cli/internal/jira"
	"strings"
	"time"
)

// Fields holds the Jira custom field IDs used to render the structured sections.
// Empty IDs are skipped.
type Fields struct {
	AcceptanceCriteria string
	StepsToReproduce   string
	ActualResult       string
	ExpectedResult     string
}

// Show fetches an issue and its comments and writes a structured, Markdown-style
// text representation to w. Custom-field sections are included only when both
// their field ID is configured and the value is non-empty.
func Show(w io.Writer, client *jira.Client, issueKey string, fields Fields) error {
	issue, err := client.GetIssue(issueKey)
	if err != nil {
		return fmt.Errorf("getting issue: %w", err)
	}

	comments, err := client.GetComments(issueKey)
	if err != nil {
		return fmt.Errorf("getting comments: %w", err)
	}

	var sb strings.Builder

	status := issue.Fields.Status.Name
	if status == "" {
		status = "-"
	}
	sb.WriteString(fmt.Sprintf("# %s: %s   [%s]\n", issue.Key, issue.Fields.Summary, status))

	writeSection(&sb, "Описание", issue.Fields.Description)
	writeSection(&sb, "Критерии готовности", issue.CustomText(fields.AcceptanceCriteria))
	writeSection(&sb, "Шаги воспроизведения", issue.CustomText(fields.StepsToReproduce))
	writeSection(&sb, "Фактический результат", issue.CustomText(fields.ActualResult))
	writeSection(&sb, "Ожидаемый результат", issue.CustomText(fields.ExpectedResult))

	if len(comments) > 0 {
		sb.WriteString("\n## Комментарии\n")
		for _, c := range comments {
			sb.WriteString(fmt.Sprintf("\n### %s (%s)\n\n", c.Author.DisplayName, formatDate(c.Created)))
			sb.WriteString(converter.WikiToMarkdown(c.Body))
			sb.WriteString("\n")
		}
	}

	_, err = io.WriteString(w, sb.String())
	return err
}

// writeSection appends a "## title" section when value is non-empty.
func writeSection(sb *strings.Builder, title, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	sb.WriteString(fmt.Sprintf("\n## %s\n\n", title))
	sb.WriteString(converter.WikiToMarkdown(value))
	sb.WriteString("\n")
}

func formatDate(jiraDate string) string {
	t, err := time.Parse("2006-01-02T15:04:05.000-0700", jiraDate)
	if err != nil {
		return jiraDate
	}
	return t.Format("2006-01-02 15:04")
}
