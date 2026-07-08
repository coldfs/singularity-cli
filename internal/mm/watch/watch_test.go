package watch

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"singularity-cli/internal/mm/client"
)

func nameByID(id string) string {
	switch id {
	case "u1":
		return "alice"
	case "u2":
		return "bob"
	case "ubot":
		return "mybot"
	default:
		return id
	}
}

func sampleThread() *client.Thread {
	return &client.Thread{
		Order: []string{"p2", "p1"}, // API often returns newest-first
		Posts: map[string]client.Post{
			"p1": {ID: "p1", CreateAt: 100, UserID: "u1", Message: "root msg", RootID: "", ChannelID: "chan1"},
			"p2": {ID: "p2", CreateAt: 200, UserID: "u2", Message: "first reply", RootID: "p1", ChannelID: "chan1"},
		},
	}
}

func TestBuildHistory(t *testing.T) {
	rootID, events, seen := buildHistory(sampleThread(), nameByID)

	if rootID != "p1" {
		t.Errorf("rootID = %q, want p1", rootID)
	}
	if !seen["p1"] || !seen["p2"] || len(seen) != 2 {
		t.Errorf("seen = %#v, want {p1,p2}", seen)
	}
	if len(events) != 2 {
		t.Fatalf("got %d history events, want 2", len(events))
	}
	// chronological: root first
	if events[0]["post_id"] != "p1" || events[0]["is_root"] != true || events[0]["author"] != "alice" {
		t.Errorf("events[0] = %#v", events[0])
	}
	if events[1]["post_id"] != "p2" || events[1]["is_root"] != false || events[1]["author"] != "bob" {
		t.Errorf("events[1] = %#v", events[1])
	}
	if events[0]["type"] != "history" {
		t.Errorf("type = %v, want history", events[0]["type"])
	}
}

func TestFullMessagesEmitted(t *testing.T) {
	long := strings.Repeat("a", 600)
	thread := &client.Thread{
		Order: []string{"p1"},
		Posts: map[string]client.Post{
			"p1": {ID: "p1", CreateAt: 100, UserID: "u1", Message: long, RootID: ""},
		},
	}
	_, events, _ := buildHistory(thread, nameByID)
	if events[0]["message"] != long {
		t.Errorf("history message truncated to %d bytes, want %d",
			len(events[0]["message"].(string)), len(long))
	}

	seen := map[string]bool{"p1": true}
	thread.Order = append([]string{"p2"}, thread.Order...)
	thread.Posts["p2"] = client.Post{ID: "p2", CreateAt: 200, UserID: "u2", Message: long, RootID: "p1"}
	replies := newReplies(thread, "p1", "", "", seen, nameByID)
	if replies[0]["message"] != long {
		t.Errorf("new_reply message truncated to %d bytes, want %d",
			len(replies[0]["message"].(string)), len(long))
	}
	if _, ok := replies[0]["message_preview"]; ok {
		t.Error("new_reply should no longer carry a message_preview field")
	}
}

func TestStartRejectsNonPositiveInterval(t *testing.T) {
	src := &fakeSource{threads: []*client.Thread{sampleThread()}, users: map[string]string{"u1": "alice", "u2": "bob"}}
	if _, _, err := start(src, Options{PostID: "p1", Interval: 0}); err == nil {
		t.Error("expected error for zero interval, got nil")
	}
}

func TestStartRejectsEmptyThread(t *testing.T) {
	empty := &client.Thread{Order: []string{}, Posts: map[string]client.Post{}}
	src := &fakeSource{threads: []*client.Thread{empty}, users: map[string]string{}}
	if _, _, err := start(src, Options{PostID: "p1", Interval: time.Second}); err == nil {
		t.Error("expected error for empty thread, got nil")
	}
}

func TestNewRepliesDetectsUnseen(t *testing.T) {
	seen := map[string]bool{"p1": true, "p2": true}
	thread := sampleThread()
	thread.Order = append([]string{"p3"}, thread.Order...)
	thread.Posts["p3"] = client.Post{ID: "p3", CreateAt: 300, UserID: "u1", Message: "second reply", RootID: "p1", ChannelID: "chan1"}

	events := newReplies(thread, "p1", "https://mm/pl/p1", "", seen, nameByID)

	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	e := events[0]
	if e["type"] != "new_reply" || e["post_id"] != "p3" || e["author"] != "alice" {
		t.Errorf("event = %#v", e)
	}
	if !seen["p3"] {
		t.Errorf("p3 should now be marked seen")
	}
}

func TestNewRepliesSelfEchoFiltered(t *testing.T) {
	seen := map[string]bool{"p1": true, "p2": true}
	thread := sampleThread()
	thread.Order = append([]string{"pbot"}, thread.Order...)
	thread.Posts["pbot"] = client.Post{ID: "pbot", CreateAt: 300, UserID: "ubot", Message: "bot self reply", RootID: "p1"}

	events := newReplies(thread, "p1", "https://mm/pl/p1", "mybot", seen, nameByID)

	if len(events) != 0 {
		t.Fatalf("got %d events, want 0 (self-echo filtered)", len(events))
	}
	if !seen["pbot"] {
		t.Errorf("pbot should be marked seen even though its event is suppressed")
	}
}

func TestNewRepliesOrdersByCreateAt(t *testing.T) {
	seen := map[string]bool{"p1": true}
	thread := &client.Thread{
		Order: []string{"pB", "pA"},
		Posts: map[string]client.Post{
			"p1": {ID: "p1", CreateAt: 100, UserID: "u1", RootID: ""},
			"pA": {ID: "pA", CreateAt: 200, UserID: "u1", Message: "earlier", RootID: "p1"},
			"pB": {ID: "pB", CreateAt: 300, UserID: "u2", Message: "later", RootID: "p1"},
		},
	}
	events := newReplies(thread, "p1", "", "", seen, nameByID)
	if len(events) != 2 || events[0]["post_id"] != "pA" || events[1]["post_id"] != "pB" {
		t.Fatalf("expected pA then pB, got %#v", events)
	}
}

func TestStartedEvent(t *testing.T) {
	got := startedEvent("p1", "https://mm/pl/p1", 15, 3, "mybot")
	want := event{
		"type":                 "started",
		"root_id":              "p1",
		"permalink":            "https://mm/pl/p1",
		"interval_sec":         15,
		"baseline_reply_count": 3,
		"ignoring_author":      "mybot",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

type fakeSource struct {
	mu      sync.Mutex
	threads []*client.Thread // returned in sequence; last one repeats
	calls   int
	users   map[string]string

	userCalls map[string]int // per-user-id GetUsersByIDs invocation count

	// failUsersFirstN, when > 0, makes the next N GetUsersByIDs calls return
	// an error instead of a result (used to simulate transient failures).
	failUsersFirstN int
	usersCallTotal  int
}

func (f *fakeSource) GetThread(string) (*client.Thread, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.calls
	if i >= len(f.threads) {
		i = len(f.threads) - 1
	}
	f.calls++
	return f.threads[i], nil
}

func (f *fakeSource) GetUsersByIDs(ids []string) ([]client.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.usersCallTotal++
	if f.userCalls == nil {
		f.userCalls = map[string]int{}
	}
	for _, id := range ids {
		f.userCalls[id]++
	}

	if f.usersCallTotal <= f.failUsersFirstN {
		return nil, fmt.Errorf("transient lookup failure")
	}

	var out []client.User
	for _, id := range ids {
		out = append(out, client.User{ID: id, Username: f.users[id]})
	}
	return out, nil
}

// callsFor returns how many times GetUsersByIDs was invoked for the given
// user id, guarded by the fakeSource mutex.
func (f *fakeSource) callsFor(id string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.userCalls[id]
}

// safeBuffer is a goroutine-safe io.Writer for capturing Run's streamed output.
type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func parseLines(t *testing.T, s string) []event {
	t.Helper()
	var out []event
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		var e event
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("bad JSON line %q: %v", line, err)
		}
		out = append(out, e)
	}
	return out
}

func TestRunEmitsStartupThenStopsOnCancel(t *testing.T) {
	src := &fakeSource{
		threads: []*client.Thread{sampleThread()},
		users:   map[string]string{"u1": "alice", "u2": "bob"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	out := &safeBuffer{}

	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, out, src, Options{PostID: "p1", Permalink: "https://mm/pl/p1", Interval: time.Hour})
	}()

	// Wait for startup output, then cancel.
	waitFor(t, func() bool { return strings.Contains(out.String(), `"started"`) })
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	events := parseLines(t, out.String())
	if events[0]["type"] != "started" {
		t.Errorf("first event = %v, want started", events[0]["type"])
	}
	last := events[len(events)-1]
	if last["type"] != "stopped" {
		t.Errorf("last event = %v, want stopped", last["type"])
	}
}

func TestRunEmitsNewReply(t *testing.T) {
	t0 := sampleThread()
	t1 := sampleThread()
	t1.Order = append([]string{"p3"}, t1.Order...)
	t1.Posts["p3"] = client.Post{ID: "p3", CreateAt: 300, UserID: "u1", Message: "new one", RootID: "p1", ChannelID: "chan1"}

	src := &fakeSource{
		threads: []*client.Thread{t0, t1},
		users:   map[string]string{"u1": "alice", "u2": "bob"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	out := &safeBuffer{}

	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, out, src, Options{PostID: "p1", Permalink: "https://mm/pl/p1", Interval: 5 * time.Millisecond})
	}()

	waitFor(t, func() bool { return strings.Contains(out.String(), `"new_reply"`) })
	cancel()
	<-done

	var found bool
	for _, e := range parseLines(t, out.String()) {
		if e["type"] == "new_reply" && e["post_id"] == "p3" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a new_reply for p3 in:\n%s", out.String())
	}
}

// TestRunCachesUsernamePerProcess drives two ticks (the initial history build
// plus one poll tick) that both reference the same author (u1) and asserts
// GetUsersByIDs is invoked exactly once for that user id, not once per tick.
func TestRunCachesUsernamePerProcess(t *testing.T) {
	t0 := sampleThread()
	t1 := sampleThread()
	t1.Order = append([]string{"p3"}, t1.Order...)
	t1.Posts["p3"] = client.Post{ID: "p3", CreateAt: 300, UserID: "u1", Message: "new one", RootID: "p1", ChannelID: "chan1"}

	src := &fakeSource{
		threads: []*client.Thread{t0, t1},
		users:   map[string]string{"u1": "alice", "u2": "bob"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	out := &safeBuffer{}

	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, out, src, Options{PostID: "p1", Permalink: "https://mm/pl/p1", Interval: 5 * time.Millisecond})
	}()

	waitFor(t, func() bool { return strings.Contains(out.String(), `"new_reply"`) })
	cancel()
	<-done

	if got := src.callsFor("u1"); got != 1 {
		t.Errorf("GetUsersByIDs called %d times for u1 across two ticks referencing it, want 1 (cached)", got)
	}
	if got := src.callsFor("u2"); got != 1 {
		t.Errorf("GetUsersByIDs called %d times for u2, want 1", got)
	}
}

// TestResolverRetriesAfterTransientFailure asserts that a failed lookup is
// NOT permanently cached: the resolver falls back to the raw id on the
// failing call but resolves the real username on a later, successful call.
func TestResolverRetriesAfterTransientFailure(t *testing.T) {
	src := &fakeSource{
		failUsersFirstN: 1,
		users:           map[string]string{"u1": "alice"},
	}
	w := &watcher{usernames: map[string]string{}, src: src}
	resolve := w.resolver()

	if got := resolve("u1"); got != "u1" {
		t.Errorf("first (failing) resolve = %q, want raw id %q", got, "u1")
	}
	if got := resolve("u1"); got != "alice" {
		t.Errorf("second (retried) resolve = %q, want %q (failure must not be cached)", got, "alice")
	}
	if got := src.callsFor("u1"); got != 2 {
		t.Errorf("GetUsersByIDs called %d times for u1, want 2 (retry after failure)", got)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func TestRunTextFormatStartupHeader(t *testing.T) {
	src := &fakeSource{
		threads: []*client.Thread{sampleThread()},
		users:   map[string]string{"u1": "alice", "u2": "bob"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	out := &safeBuffer{}

	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, out, src, Options{PostID: "p1", Permalink: "https://mm/pl/p1", Interval: time.Hour, Format: "text"})
	}()

	waitFor(t, func() bool { return strings.Contains(out.String(), "▶ watching thread") })
	cancel()
	<-done

	s := out.String()
	if strings.Contains(s, "{") {
		t.Errorf("text mode must not emit JSON, got:\n%s", s)
	}
	if !strings.Contains(s, "@alice (root)") {
		t.Errorf("text mode should render history header, got:\n%s", s)
	}
}
