package watch

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"singularity-cli/internal/mm/client"
)

// sampleChannel: два корневых поста и один реплай между ними.
func sampleChannel() *client.Thread {
	return &client.Thread{
		Order: []string{"r2", "rep1", "r1"}, // API отдаёт новые первыми
		Posts: map[string]client.Post{
			"r1":   {ID: "r1", CreateAt: 100, UserID: "u1", Message: "первый корень", RootID: "", ChannelID: "chan1"},
			"rep1": {ID: "rep1", CreateAt: 200, UserID: "u2", Message: "реплай", RootID: "r1", ChannelID: "chan1"},
			"r2":   {ID: "r2", CreateAt: 300, UserID: "u2", Message: "второй корень", RootID: "", ChannelID: "chan1"},
		},
	}
}

func TestBuildChannelHistoryLimitsToRoots(t *testing.T) {
	events, seen := buildChannelHistory(sampleChannel(), "chan1", "https://mm/team/pl/", 1, nameByID)

	if len(seen) != 3 {
		t.Errorf("seen = %#v, want all 3 posts marked", seen)
	}
	if len(events) != 1 {
		t.Fatalf("got %d history events, want 1 (только последний корень)", len(events))
	}
	e := events[0]
	if e["type"] != "history" || e["post_id"] != "r2" || e["channel_id"] != "chan1" {
		t.Errorf("event = %#v", e)
	}
	if e["permalink"] != "https://mm/team/pl/r2" {
		t.Errorf("permalink = %v, want https://mm/team/pl/r2", e["permalink"])
	}
	if e["author"] != "bob" {
		t.Errorf("author = %v, want bob", e["author"])
	}
}

func TestBuildChannelHistoryZeroEmitsNothing(t *testing.T) {
	events, seen := buildChannelHistory(sampleChannel(), "chan1", "https://mm/team/pl/", 0, nameByID)
	if len(events) != 0 {
		t.Errorf("history=0 must emit nothing, got %#v", events)
	}
	if len(seen) != 3 {
		t.Errorf("baseline must mark all posts seen, got %#v", seen)
	}
}

func TestNewChannelPostsRootsOnly(t *testing.T) {
	seen := map[string]bool{"r1": true, "rep1": true, "r2": true}
	ch := sampleChannel()
	ch.Posts["rep2"] = client.Post{ID: "rep2", CreateAt: 400, UserID: "u1", Message: "новый реплай", RootID: "r2", ChannelID: "chan1"}
	ch.Posts["r3"] = client.Post{ID: "r3", CreateAt: 500, UserID: "u1", Message: "новый корень", RootID: "", ChannelID: "chan1"}

	events := newChannelPosts(ch, "chan1", "https://mm/team/pl/", "", seen, nameByID)

	if len(events) != 1 {
		t.Fatalf("got %d events, want 1 (реплаи не эмитятся)", len(events))
	}
	e := events[0]
	if e["type"] != "new_post" || e["post_id"] != "r3" || e["channel_id"] != "chan1" {
		t.Errorf("event = %#v", e)
	}
	if e["permalink"] != "https://mm/team/pl/r3" {
		t.Errorf("permalink = %v", e["permalink"])
	}
	if !seen["rep2"] || !seen["r3"] {
		t.Errorf("новые посты (включая реплаи) должны попадать в seen: %#v", seen)
	}
}

func TestNewChannelPostsIgnoreAuthor(t *testing.T) {
	seen := map[string]bool{"r1": true, "rep1": true, "r2": true}
	ch := sampleChannel()
	ch.Posts["rbot"] = client.Post{ID: "rbot", CreateAt: 400, UserID: "ubot", Message: "echo", RootID: "", ChannelID: "chan1"}

	events := newChannelPosts(ch, "chan1", "https://mm/team/pl/", "mybot", seen, nameByID)

	if len(events) != 0 {
		t.Fatalf("self-echo must be suppressed, got %#v", events)
	}
	if !seen["rbot"] {
		t.Error("suppressed post must still be marked seen")
	}
}

func TestNewChannelPostsChronological(t *testing.T) {
	seen := map[string]bool{"r1": true, "rep1": true, "r2": true}
	ch := sampleChannel()
	ch.Posts["rB"] = client.Post{ID: "rB", CreateAt: 500, UserID: "u1", Message: "later", RootID: "", ChannelID: "chan1"}
	ch.Posts["rA"] = client.Post{ID: "rA", CreateAt: 400, UserID: "u2", Message: "earlier", RootID: "", ChannelID: "chan1"}

	events := newChannelPosts(ch, "chan1", "https://mm/team/pl/", "", seen, nameByID)
	if len(events) != 2 || events[0]["post_id"] != "rA" || events[1]["post_id"] != "rB" {
		t.Fatalf("expected rA then rB, got %#v", events)
	}
}

type fakeChannelSource struct {
	mu    sync.Mutex
	pages []*client.Thread // возвращаются по очереди; последняя повторяется
	calls int
	users map[string]string

	perPages []int // записанные per_page входящих вызовов
}

func (f *fakeChannelSource) GetChannelPosts(channelID string, perPage int) (*client.Thread, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.perPages = append(f.perPages, perPage)
	i := f.calls
	if i >= len(f.pages) {
		i = len(f.pages) - 1
	}
	f.calls++
	return f.pages[i], nil
}

func (f *fakeChannelSource) GetUsersByIDs(ids []string) ([]client.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []client.User
	for _, id := range ids {
		out = append(out, client.User{ID: id, Username: f.users[id]})
	}
	return out, nil
}

func TestRunChannelEmitsStartedHistoryNewPost(t *testing.T) {
	c0 := sampleChannel()
	c1 := sampleChannel()
	c1.Posts["r3"] = client.Post{ID: "r3", CreateAt: 500, UserID: "u1", Message: "свежий корень", RootID: "", ChannelID: "chan1"}

	src := &fakeChannelSource{
		pages: []*client.Thread{c0, c1},
		users: map[string]string{"u1": "alice", "u2": "bob"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	out := &safeBuffer{}

	done := make(chan error, 1)
	go func() {
		done <- RunChannel(ctx, out, src, ChannelOptions{
			ChannelID:     "chan1",
			ChannelName:   "town-square",
			PermalinkBase: "https://mm/team/pl/",
			History:       1,
			Interval:      5 * time.Millisecond,
		})
	}()

	waitFor(t, func() bool { return strings.Contains(out.String(), `"new_post"`) })
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("RunChannel returned error: %v", err)
	}

	events := parseLines(t, out.String())
	first := events[0]
	if first["type"] != "started" || first["channel_id"] != "chan1" || first["channel"] != "town-square" {
		t.Errorf("started = %#v", first)
	}
	if asInt(first["history_count"]) != 1 {
		t.Errorf("history_count = %v, want 1", first["history_count"])
	}
	if events[1]["type"] != "history" || events[1]["post_id"] != "r2" {
		t.Errorf("events[1] = %#v, want history r2", events[1])
	}
	var sawNew bool
	for _, e := range events {
		if e["type"] == "new_post" && e["post_id"] == "r3" && e["author"] == "alice" {
			sawNew = true
		}
	}
	if !sawNew {
		t.Errorf("expected new_post for r3 in:\n%s", out.String())
	}
	if events[len(events)-1]["type"] != "stopped" {
		t.Errorf("last event = %#v, want stopped", events[len(events)-1])
	}
}

func TestRunChannelInitialFetchCoversHistory(t *testing.T) {
	src := &fakeChannelSource{
		pages: []*client.Thread{sampleChannel()},
		users: map[string]string{"u1": "alice", "u2": "bob"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	out := &safeBuffer{}

	done := make(chan error, 1)
	go func() {
		done <- RunChannel(ctx, out, src, ChannelOptions{
			ChannelID: "chan1", PermalinkBase: "https://mm/team/pl/",
			History: 200, Interval: time.Hour,
		})
	}()
	waitFor(t, func() bool { return strings.Contains(out.String(), `"started"`) })
	cancel()
	<-done

	src.mu.Lock()
	defer src.mu.Unlock()
	if len(src.perPages) == 0 || src.perPages[0] != 200 {
		t.Errorf("initial per_page = %v, want first fetch 200 (max(60, history))", src.perPages)
	}
}

func TestChannelTextFormat(t *testing.T) {
	started := channelStartedEvent("chan1", "town-square", 15, 0, "")
	if s := formatText(started); !strings.Contains(s, "▶ watching channel town-square") {
		t.Errorf("started text = %q", s)
	}
	post := newPostEvent("chan1", "r3", "alice", 1700000000000, "привет", "https://mm/team/pl/r3")
	if s := formatText(post); !strings.Contains(s, "@alice") || !strings.HasPrefix(s, "▸") {
		t.Errorf("new_post text = %q", s)
	}
}
