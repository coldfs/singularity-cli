package watch

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"time"

	"singularity-cli/internal/mm/client"
)

// sortedPosts returns the thread's posts in chronological order (by create_at,
// ties broken by id for determinism).
func sortedPosts(thread *client.Thread) []client.Post {
	posts := make([]client.Post, 0, len(thread.Posts))
	for _, p := range thread.Posts {
		posts = append(posts, p)
	}
	sort.SliceStable(posts, func(i, j int) bool {
		if posts[i].CreateAt != posts[j].CreateAt {
			return posts[i].CreateAt < posts[j].CreateAt
		}
		return posts[i].ID < posts[j].ID
	})
	return posts
}

// buildHistory seeds the seen-set with every existing post and returns one
// history event per post in chronological order, plus the resolved thread root id.
// History messages are emitted in full (untruncated): their purpose is to give
// the consumer the complete thread context before new replies arrive.
func buildHistory(thread *client.Thread, username func(userID string) string) (rootID string, events []event, seen map[string]bool) {
	seen = make(map[string]bool, len(thread.Posts))
	posts := sortedPosts(thread)

	for _, p := range posts {
		seen[p.ID] = true
		if p.RootID == "" && rootID == "" {
			rootID = p.ID // first root in chronological order (deterministic)
		}
	}
	if rootID == "" && len(posts) > 0 {
		rootID = posts[0].ID // fallback: earliest post
	}

	for _, p := range posts {
		events = append(events, historyEvent(
			rootID, p.ID, username(p.UserID), p.CreateAt, p.Message, p.RootID == "",
		))
	}
	return rootID, events, seen
}

// newReplies returns a new_reply event for each post not already in seen, in
// chronological order. Every unseen post is marked seen (including self-echo
// posts, which are marked but not emitted).
func newReplies(thread *client.Thread, rootID, permalink, ignoreAuthor string, seen map[string]bool, username func(userID string) string) []event {
	var events []event
	for _, p := range sortedPosts(thread) {
		if seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		author := username(p.UserID)
		if ignoreAuthor != "" && author == ignoreAuthor {
			continue // self-echo: own bot's post shouldn't trigger a reply event
		}
		events = append(events, newReplyEvent(
			rootID, p.ID, author, p.CreateAt, p.Message, permalink,
		))
	}
	return events
}

type Source interface {
	GetThread(postID string) (*client.Thread, error)
	GetUsersByIDs(ids []string) ([]client.User, error)
}

type Options struct {
	PostID       string
	Permalink    string
	IgnoreAuthor string
	Interval     time.Duration
	Format       string // "json" (default) or "text"
}

// emit writes one event to out. In "text" format it renders a human-readable
// block; otherwise (default) it writes a line-delimited JSON object.
func emit(out io.Writer, format string, e event) {
	if format == "text" {
		fmt.Fprint(out, formatText(e))
		return
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	fmt.Fprintln(out, string(b))
}

type watcher struct {
	rootID       string
	permalink    string
	ignoreAuthor string
	seen         map[string]bool
	usernames    map[string]string
	src          Source
}

// resolver returns a cached user-id → username lookup backed by the Source.
func (w *watcher) resolver() func(string) string {
	return newResolver(w.usernames, w.src.GetUsersByIDs)
}

// newResolver returns a user-id → username lookup that caches successes in
// cache and falls back to the raw id on failure.
func newResolver(cache map[string]string, lookup func([]string) ([]client.User, error)) func(string) string {
	return func(userID string) string {
		if u, ok := cache[userID]; ok {
			return u
		}
		users, err := lookup([]string{userID})
		if err != nil || len(users) == 0 || users[0].Username == "" {
			// Do not cache a failed/empty lookup: it may be a transient
			// error, so the next tick retries instead of permanently
			// poisoning the display name to the raw id.
			return userID
		}
		cache[userID] = users[0].Username
		return users[0].Username
	}
}

// start performs the initial fetch, seeds history + seen-set, and returns the
// watcher plus the events to emit before the poll loop begins.
func start(src Source, opts Options) (*watcher, []event, error) {
	if opts.Interval <= 0 {
		return nil, nil, fmt.Errorf("interval must be positive, got %v", opts.Interval)
	}
	thread, err := src.GetThread(opts.PostID)
	if err != nil {
		return nil, nil, err
	}
	if len(thread.Posts) == 0 {
		return nil, nil, fmt.Errorf("thread %q has no posts", opts.PostID)
	}
	w := &watcher{
		permalink:    opts.Permalink,
		ignoreAuthor: opts.IgnoreAuthor,
		usernames:    map[string]string{},
		src:          src,
	}
	rootID, hist, seen := buildHistory(thread, w.resolver())
	w.rootID = rootID
	w.seen = seen

	events := []event{startedEvent(rootID, opts.Permalink, int(opts.Interval/time.Second), len(seen)-1, opts.IgnoreAuthor)}
	events = append(events, hist...)
	return w, events, nil
}

// Run follows a thread until ctx is cancelled, streaming JSON events to out.
func Run(ctx context.Context, out io.Writer, src Source, opts Options) error {
	w, events, err := start(src, opts)
	if err != nil {
		emit(out, opts.Format, errorEvent(err.Error()))
		return err
	}
	for _, e := range events {
		emit(out, opts.Format, e)
	}

	resolve := w.resolver()
	ticker := time.NewTicker(opts.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			emit(out, opts.Format, stoppedEvent("signal"))
			return nil
		case <-ticker.C:
			thread, err := w.src.GetThread(w.rootID)
			if err != nil {
				emit(out, opts.Format, errorEvent(err.Error()))
				continue
			}
			for _, e := range newReplies(thread, w.rootID, w.permalink, w.ignoreAuthor, w.seen, resolve) {
				emit(out, opts.Format, e)
			}
		}
	}
}
