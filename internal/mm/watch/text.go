package watch

import (
	"fmt"
	"strings"
	"time"
)

// formatText renders one event as a human-readable block for `watch --format text`.
// Each block ends with a blank line so entries are visually separated in the
// live stream. An unrecognized event type renders as an empty string.
func formatText(e event) string {
	switch e["type"] {
	case "started":
		var line string
		if ch := asString(e["channel"]); ch != "" {
			line = fmt.Sprintf("▶ watching channel %s · every %ds · %d history posts",
				ch, asInt(e["interval_sec"]), asInt(e["history_count"]))
		} else {
			line = fmt.Sprintf("▶ watching thread %s · every %ds · %d prior replies",
				asString(e["root_id"]), asInt(e["interval_sec"]), asInt(e["baseline_reply_count"]))
		}
		if muting := asString(e["ignoring_author"]); muting != "" {
			line += " · muting @" + muting
		}
		return line + "\n\n"
	case "history":
		return formatPost("·", e, asBool(e["is_root"]))
	case "new_reply", "new_post":
		return formatPost("▸", e, false)
	case "error":
		return fmt.Sprintf("! error  %s\n\n", asString(e["detail"]))
	case "stopped":
		return fmt.Sprintf("■ stopped (%s)\n\n", asString(e["reason"]))
	default:
		return ""
	}
}

// formatPost renders a history/new_reply entry: a header line (marker, local
// time, author, optional (root) tag) followed by the full message body, each
// non-empty line indented four spaces, then a blank separator line.
func formatPost(marker string, e event, isRoot bool) string {
	ts := time.UnixMilli(asInt64(e["create_at"])).Format("15:04:05")
	head := fmt.Sprintf("%s %s @%s", marker, ts, asString(e["author"]))
	if isRoot {
		head += " (root)"
	}

	var b strings.Builder
	b.WriteString(head)
	b.WriteString("\n")
	// Trim trailing newlines so the message's own blank tail doesn't stack with
	// the entry separator below; an empty message renders just the header.
	msg := strings.TrimRight(asString(e["message"]), "\n")
	if msg != "" {
		for _, ln := range strings.Split(msg, "\n") {
			if ln == "" {
				b.WriteString("\n")
			} else {
				b.WriteString("    ")
				b.WriteString(ln)
				b.WriteString("\n")
			}
		}
	}
	b.WriteString("\n")
	return b.String()
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%v", v)
}

func asBool(v any) bool {
	b, _ := v.(bool)
	return b
}

func asInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func asInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	}
	return 0
}
