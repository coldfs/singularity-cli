package formatter

import (
	"fmt"
	"strings"
	"time"

	"singularity-cli/internal/mm/client"
)

func FormatThread(thread *client.Thread, users map[string]client.User) string {
	var sb strings.Builder
	sb.WriteString("# Thread\n")

	order := deduplicated(reversed(thread.Order))
	for i, postID := range order {
		post, ok := thread.Posts[postID]
		if !ok {
			continue
		}

		sb.WriteString("\n")

		user, ok := users[post.UserID]
		username := post.UserID
		if ok {
			username = user.Username
		}

		ts := time.UnixMilli(post.CreateAt).UTC().Format("02 Jan 2006 15:04")
		fmt.Fprintf(&sb, "**@%s** · %s\n\n", username, ts)
		sb.WriteString(post.Message)
		sb.WriteString("\n")

		if i < len(order)-1 {
			sb.WriteString("\n---\n")
		}
	}

	return sb.String()
}

func reversed(s []string) []string {
	r := make([]string, len(s))
	for i, v := range s {
		r[len(s)-1-i] = v
	}
	return r
}

func deduplicated(s []string) []string {
	seen := make(map[string]struct{}, len(s))
	r := make([]string, 0, len(s))
	for _, v := range s {
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			r = append(r, v)
		}
	}
	return r
}
