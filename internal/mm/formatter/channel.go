package formatter

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"singularity-cli/internal/mm/client"
)

// LatestRoots возвращает последние n корневых постов страницы канала в
// хронологическом порядке (create_at, тай-брейк по id).
func LatestRoots(page *client.Thread, n int) []client.Post {
	var roots []client.Post
	for _, p := range page.Posts {
		if p.RootID == "" {
			roots = append(roots, p)
		}
	}
	sort.Slice(roots, func(i, j int) bool {
		if roots[i].CreateAt != roots[j].CreateAt {
			return roots[i].CreateAt < roots[j].CreateAt
		}
		return roots[i].ID < roots[j].ID
	})
	if n < len(roots) {
		roots = roots[len(roots)-n:]
	}
	return roots
}

// FormatChannelPosts рендерит корневые посты канала как Markdown в стиле
// FormatThread; у каждого поста — пермалинк его треда.
func FormatChannelPosts(channelName string, posts []client.Post, users map[string]client.User, permalinkBase string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# Channel %s\n", channelName)

	for i, post := range posts {
		sb.WriteString("\n")

		username := post.UserID
		if u, ok := users[post.UserID]; ok && u.Username != "" {
			username = u.Username
		}

		ts := time.UnixMilli(post.CreateAt).UTC().Format("02 Jan 2006 15:04")
		fmt.Fprintf(&sb, "**@%s** · %s · %s\n\n", username, ts, permalinkBase+post.ID)
		sb.WriteString(post.Message)
		sb.WriteString("\n")

		if i < len(posts)-1 {
			sb.WriteString("\n---\n")
		}
	}

	return sb.String()
}
