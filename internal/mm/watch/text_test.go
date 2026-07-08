package watch

import (
	"testing"
	"time"
)

func hhmmss(ms int64) string { return time.UnixMilli(ms).Format("15:04:05") }

func TestFormatHistoryNonRoot(t *testing.T) {
	e := historyEvent("root1", "p2", "bob", 1704103200000, "a reply", false)
	got := formatText(e)
	want := "· " + hhmmss(1704103200000) + " @bob\n    a reply\n\n"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestFormatTrailingNewlineSingleBlank(t *testing.T) {
	// A message ending in newline must not stack an extra blank line before the
	// entry separator: exactly one trailing blank line.
	e := newReplyEvent("root1", "p9", "carol", 1704103200000, "done\n", "")
	got := formatText(e)
	want := "▸ " + hhmmss(1704103200000) + " @carol\n    done\n\n"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestFormatEmptyMessageHeaderOnly(t *testing.T) {
	e := newReplyEvent("root1", "p9", "carol", 1704103200000, "", "")
	got := formatText(e)
	want := "▸ " + hhmmss(1704103200000) + " @carol\n\n"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestFormatStarted(t *testing.T) {
	e := startedEvent("root1", "https://mm/pl/root1", 15, 2, "sannat")
	got := formatText(e)
	want := "▶ watching thread root1 · every 15s · 2 prior replies · muting @sannat\n\n"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestFormatStartedNoMuting(t *testing.T) {
	e := startedEvent("root1", "", 30, 0, "")
	got := formatText(e)
	want := "▶ watching thread root1 · every 30s · 0 prior replies\n\n"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestFormatHistoryRoot(t *testing.T) {
	e := historyEvent("root1", "root1", "alice", 1704103200000, "hello world", true)
	got := formatText(e)
	want := "· " + hhmmss(1704103200000) + " @alice (root)\n    hello world\n\n"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestFormatNewReplyMultiline(t *testing.T) {
	msg := "line one\n\nline three"
	e := newReplyEvent("root1", "p9", "carol", 1704103200000, msg, "https://mm/pl/root1")
	got := formatText(e)
	want := "▸ " + hhmmss(1704103200000) + " @carol\n" +
		"    line one\n" +
		"\n" +
		"    line three\n\n"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestFormatErrorAndStopped(t *testing.T) {
	if got := formatText(errorEvent("boom")); got != "! error  boom\n\n" {
		t.Errorf("error: got %q", got)
	}
	if got := formatText(stoppedEvent("signal")); got != "■ stopped (signal)\n\n" {
		t.Errorf("stopped: got %q", got)
	}
}

func TestFormatUnknownTypeEmpty(t *testing.T) {
	if got := formatText(event{"type": "mystery"}); got != "" {
		t.Errorf("unknown type should render empty, got %q", got)
	}
}
