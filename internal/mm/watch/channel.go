package watch

import (
	"context"
	"fmt"
	"io"
	"time"

	"singularity-cli/internal/mm/client"
)

// channelPerPage — размер страницы опроса канала. Посты сверх страницы между
// двумя тиками будут пропущены; при штатных интервалах это нереалистично.
const channelPerPage = 60

type ChannelSource interface {
	GetChannelPosts(channelID string, perPage int) (*client.Thread, error)
	GetUsersByIDs(ids []string) ([]client.User, error)
}

type ChannelOptions struct {
	ChannelID     string
	ChannelName   string
	PermalinkBase string // префикс пермалинка поста: <server>/<team>/pl/
	IgnoreAuthor  string
	History       int // сколько последних корневых постов отдать как history
	Interval      time.Duration
	Format        string // "json" (default) или "text"
}

// buildChannelHistory помечает все посты страницы как seen и возвращает
// последние history корневых постов канала как history-события в
// хронологическом порядке. Реплаи в history не попадают.
func buildChannelHistory(page *client.Thread, channelID, permalinkBase string, history int, username func(userID string) string) ([]event, map[string]bool) {
	seen := make(map[string]bool, len(page.Posts))
	var roots []client.Post
	for _, p := range sortedPosts(page) {
		seen[p.ID] = true
		if p.RootID == "" {
			roots = append(roots, p)
		}
	}
	if history < len(roots) {
		roots = roots[len(roots)-history:]
	}
	var events []event
	for _, p := range roots {
		events = append(events, channelHistoryEvent(
			channelID, p.ID, username(p.UserID), p.CreateAt, p.Message, permalinkBase+p.ID,
		))
	}
	return events, seen
}

// newChannelPosts возвращает new_post-событие для каждого невиданного
// корневого поста в хронологическом порядке. Все невиданные посты (включая
// реплаи и подавленные ignore-author) помечаются seen.
func newChannelPosts(page *client.Thread, channelID, permalinkBase, ignoreAuthor string, seen map[string]bool, username func(userID string) string) []event {
	var events []event
	for _, p := range sortedPosts(page) {
		if seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		if p.RootID != "" {
			continue // за реплаями следит тредовый watch
		}
		author := username(p.UserID)
		if ignoreAuthor != "" && author == ignoreAuthor {
			continue // self-echo: собственный пост бота не событие
		}
		events = append(events, newPostEvent(
			channelID, p.ID, author, p.CreateAt, p.Message, permalinkBase+p.ID,
		))
	}
	return events
}

// RunChannel следит за корневыми постами канала до отмены ctx, стримя события в out.
func RunChannel(ctx context.Context, out io.Writer, src ChannelSource, opts ChannelOptions) error {
	if opts.Interval <= 0 {
		err := fmt.Errorf("interval must be positive, got %v", opts.Interval)
		emit(out, opts.Format, errorEvent(err.Error()))
		return err
	}
	perPage := channelPerPage
	if opts.History > perPage {
		perPage = opts.History
	}
	page, err := src.GetChannelPosts(opts.ChannelID, perPage)
	if err != nil {
		emit(out, opts.Format, errorEvent(err.Error()))
		return err
	}
	usernames := map[string]string{}
	resolve := newResolver(usernames, src.GetUsersByIDs)
	hist, seen := buildChannelHistory(page, opts.ChannelID, opts.PermalinkBase, opts.History, resolve)

	emit(out, opts.Format, channelStartedEvent(
		opts.ChannelID, opts.ChannelName, int(opts.Interval/time.Second), len(hist), opts.IgnoreAuthor,
	))
	for _, e := range hist {
		emit(out, opts.Format, e)
	}

	ticker := time.NewTicker(opts.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			emit(out, opts.Format, stoppedEvent("signal"))
			return nil
		case <-ticker.C:
			page, err := src.GetChannelPosts(opts.ChannelID, channelPerPage)
			if err != nil {
				emit(out, opts.Format, errorEvent(err.Error()))
				continue
			}
			for _, e := range newChannelPosts(page, opts.ChannelID, opts.PermalinkBase, opts.IgnoreAuthor, seen, resolve) {
				emit(out, opts.Format, e)
			}
		}
	}
}
