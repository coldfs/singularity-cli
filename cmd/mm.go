package cmd

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"path"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"singularity-cli/internal/config"
	"singularity-cli/internal/mm/client"
	"singularity-cli/internal/mm/formatter"
	"singularity-cli/internal/mm/watch"
)

func newMMCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "mm", Short: "Треды и посты Mattermost"}
	cmd.AddCommand(newMMGetCmd(), newMMWatchCmd(), newMMReplyCmd(), newMMPostCmd(), newMMDeleteCmd())
	return cmd
}

func mmToken(cmd *cobra.Command) (string, error) {
	cfg, err := loadConfig()
	if err != nil {
		return "", err
	}
	if cfg.MM == nil || cfg.MM.Token == "" {
		done, err := maybeInteractiveSetup(cmd, "mm")
		if err != nil {
			return "", err
		}
		if !done {
			return "", errNotConfigured("mm")
		}
		if cfg, err = loadConfig(); err != nil {
			return "", err
		}
	}
	return cfg.MM.Token, nil
}

// parseThreadURL — перенос из mattermost-cli cmd/root.go, бит-в-бит.
func parseThreadURL(raw string) (serverURL, postID string, err error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("invalid URL: %w", err)
	}
	serverURL = parsed.Scheme + "://" + parsed.Host
	postID = path.Base(strings.TrimRight(parsed.Path, "/"))
	if postID == "" || postID == "." {
		return "", "", fmt.Errorf("could not extract post ID from URL: %s", raw)
	}
	return serverURL, postID, nil
}

// parseChannelURL разбирает URL канала вида
// https://mm.example.com/<team>/channels/<channel>.
func parseChannelURL(raw string) (serverURL, team, channel string, err error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", "", "", fmt.Errorf("invalid URL: %w", err)
	}
	segs := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(segs) != 3 || segs[1] != "channels" || segs[0] == "" || segs[2] == "" {
		return "", "", "", fmt.Errorf("не URL канала (ожидается https://server/team/channels/name): %s", raw)
	}
	return parsed.Scheme + "://" + parsed.Host, segs[0], segs[2], nil
}

// parseTeamURL разбирает Адрес team вида https://mm.example.com/<team>.
func parseTeamURL(raw string) (serverURL, team string, err error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("invalid URL: %w", err)
	}
	team = strings.Trim(parsed.Path, "/")
	if team == "" || strings.Contains(team, "/") {
		return "", "", fmt.Errorf("не Адрес team (ожидается https://server/team): %s", raw)
	}
	return parsed.Scheme + "://" + parsed.Host, team, nil
}

// mmTeamURL возвращает дефолтный Адрес team: из конфига, а при его отсутствии
// в TTY-сеансе — спрашивает и запоминает (по образцу maybeInteractiveSetup).
func mmTeamURL(cmd *cobra.Command) (serverURL, team string, err error) {
	cfg, err := loadConfig()
	if err != nil {
		return "", "", err
	}
	raw := ""
	if cfg.MM != nil {
		raw = cfg.MM.TeamURL
	}
	if raw == "" {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return "", "", fmt.Errorf("Адрес team не настроен: укажи URL канала целиком или запусти 'singularity-cli auth mm'")
		}
		raw, err = prompt(cmd, cmdStdin(cmd), "Адрес team (например https://mm.example.com/myteam)", "")
		if err != nil {
			return "", "", err
		}
		raw = ensureScheme(raw)
		if _, _, err := parseTeamURL(raw); err != nil {
			return "", "", err
		}
		// Сохраняем в файл без env-наложений (env-значения не должны попадать в конфиг).
		fileCfg, err := config.Load()
		if err != nil {
			return "", "", err
		}
		if fileCfg.MM == nil {
			fileCfg.MM = &config.MM{}
		}
		fileCfg.MM.TeamURL = raw
		if err := config.Save(fileCfg); err != nil {
			return "", "", err
		}
	}
	return parseTeamURL(raw)
}

func collectUserIDs(thread *client.Thread) []string {
	set := map[string]bool{}
	for _, p := range thread.Posts {
		set[p.UserID] = true
	}
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func mmClientFor(cmd *cobra.Command, rawURL string) (*client.Client, string, error) {
	token, err := mmToken(cmd)
	if err != nil {
		return nil, "", err
	}
	serverURL, postID, err := parseThreadURL(rawURL)
	if err != nil {
		return nil, "", err
	}
	return client.NewClient(serverURL, token), postID, nil
}

type mmPostJSON struct {
	ID       string `json:"id"`
	Author   string `json:"author"`
	CreateAt int64  `json:"create_at"`
	Message  string `json:"message"`
}

func newMMGetCmd() *cobra.Command {
	var outputFile string
	cmd := &cobra.Command{
		Use:   "get <url>",
		Short: "Прочитать тред как Markdown",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, postID, err := mmClientFor(cmd, args[0])
			if err != nil {
				return err
			}
			thread, err := c.GetThread(postID)
			if err != nil {
				return fmt.Errorf("failed to fetch thread: %w", err)
			}
			users, err := c.GetUsersByIDs(collectUserIDs(thread))
			if err != nil {
				return fmt.Errorf("failed to fetch users: %w", err)
			}
			userMap := make(map[string]client.User, len(users))
			for _, u := range users {
				userMap[u.ID] = u
			}
			if jsonOut {
				_, rootID, err := replyTarget(thread)
				if err != nil {
					return err
				}
				out := struct {
					RootID string       `json:"root_id"`
					Posts  []mmPostJSON `json:"posts"`
				}{RootID: rootID, Posts: []mmPostJSON{}}
				ordered := make([]client.Post, 0, len(thread.Posts))
				for _, p := range thread.Posts {
					ordered = append(ordered, p)
				}
				sort.Slice(ordered, func(i, j int) bool {
					if ordered[i].CreateAt != ordered[j].CreateAt {
						return ordered[i].CreateAt < ordered[j].CreateAt
					}
					return ordered[i].ID < ordered[j].ID
				})
				for _, p := range ordered {
					author := p.UserID
					if u, ok := userMap[p.UserID]; ok && u.Username != "" {
						author = u.Username
					}
					out.Posts = append(out.Posts, mmPostJSON{ID: p.ID, Author: author, CreateAt: p.CreateAt, Message: p.Message})
				}
				return printJSON(cmd, out)
			}
			output := formatter.FormatThread(thread, userMap)
			if outputFile != "" {
				if err := os.WriteFile(outputFile, []byte(output), 0o644); err != nil {
					return fmt.Errorf("failed to write output file: %w", err)
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "Saved to %s\n", outputFile)
				return nil
			}
			fmt.Fprint(cmd.OutOrStdout(), output)
			return nil
		},
	}
	cmd.Flags().StringVarP(&outputFile, "output", "o", "", "записать вывод в файл")
	return cmd
}

func newMMWatchCmd() *cobra.Command {
	var interval int
	var ignoreAuthor string
	var format string
	cmd := &cobra.Command{
		Use:   "watch <url>",
		Short: "Наблюдать за тредом, стримить события (JSONL по умолчанию)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if format != "json" && format != "text" {
				return fmt.Errorf(`--format must be "json" or "text", got %q`, format)
			}
			if interval <= 0 {
				return fmt.Errorf("--interval must be a positive number of seconds, got %d", interval)
			}
			c, postID, err := mmClientFor(cmd, args[0])
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return watch.Run(ctx, cmd.OutOrStdout(), c, watch.Options{
				PostID:       postID,
				Permalink:    args[0],
				IgnoreAuthor: ignoreAuthor,
				Interval:     time.Duration(interval) * time.Second,
				Format:       format,
			})
		},
	}
	cmd.Flags().IntVar(&interval, "interval", 15, "интервал опроса, сек")
	cmd.Flags().StringVar(&ignoreAuthor, "ignore-author", "", "username, чьи посты не эмитить как new_reply")
	cmd.Flags().StringVar(&format, "format", "json", `формат событий: "json" или "text"`)
	return cmd
}

// replyTarget — перенос из mattermost-cli cmd/reply.go, бит-в-бит
// (детерминированный выбор корня: минимальный create_at, тай-брейк по id).
func replyTarget(thread *client.Thread) (channelID, rootID string, err error) {
	var root *client.Post
	for id := range thread.Posts {
		p := thread.Posts[id]
		if p.RootID != "" {
			continue
		}
		if root == nil || p.CreateAt < root.CreateAt || (p.CreateAt == root.CreateAt && p.ID < root.ID) {
			cp := p
			root = &cp
		}
	}
	if root == nil {
		return "", "", fmt.Errorf("could not find thread root post")
	}
	return root.ChannelID, root.ID, nil
}

func newMMReplyCmd() *cobra.Command {
	var message string
	cmd := &cobra.Command{
		Use:   "reply <url>",
		Short: "Ответить в тред",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, postID, err := mmClientFor(cmd, args[0])
			if err != nil {
				return err
			}
			thread, err := c.GetThread(postID)
			if err != nil {
				return fmt.Errorf("failed to fetch thread: %w", err)
			}
			channelID, rootID, err := replyTarget(thread)
			if err != nil {
				return err
			}
			post, err := c.CreatePost(channelID, rootID, message)
			if err != nil {
				return fmt.Errorf("failed to post reply: %w", err)
			}
			if jsonOut {
				return printJSON(cmd, map[string]string{"post_id": post.ID, "root_id": rootID})
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "Posted reply %s to thread %s\n", post.ID, rootID)
			return nil
		},
	}
	cmd.Flags().StringVarP(&message, "message", "m", "", "текст сообщения (обязателен)")
	_ = cmd.MarkFlagRequired("message")
	return cmd
}

func newMMDeleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "delete <url>",
		Short: "Удалить свой пост по permalink",
		Long:  "Удалить свой пост по permalink. Внимание: удаление корневого поста удаляет весь тред.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, postID, err := mmClientFor(cmd, args[0])
			if err != nil {
				return err
			}
			post, err := c.GetPost(postID)
			if err != nil {
				return fmt.Errorf("failed to fetch post: %w", err)
			}
			me, err := c.GetMe()
			if err != nil {
				return fmt.Errorf("failed to fetch current user: %w", err)
			}
			if post.UserID != me.ID {
				return fmt.Errorf("нельзя удалить чужой пост (автор %s)", post.UserID)
			}
			if err := c.DeletePost(postID); err != nil {
				return fmt.Errorf("failed to delete post: %w", err)
			}
			if jsonOut {
				return printJSON(cmd, map[string]string{"post_id": postID})
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "Deleted post %s\n", postID)
			return nil
		},
	}
	return cmd
}

func newMMPostCmd() *cobra.Command {
	var message string
	cmd := &cobra.Command{
		Use:   "post <канал>",
		Short: "Опубликовать пост в канал (URL канала или имя)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			token, err := mmToken(cmd)
			if err != nil {
				return err
			}
			var serverURL, team, channelName string
			if strings.Contains(args[0], "://") {
				serverURL, team, channelName, err = parseChannelURL(args[0])
			} else {
				channelName = args[0]
				serverURL, team, err = mmTeamURL(cmd)
			}
			if err != nil {
				return err
			}
			c := client.NewClient(serverURL, token)
			channel, err := c.GetChannelByName(team, channelName)
			if err != nil {
				return fmt.Errorf("failed to resolve channel: %w", err)
			}
			post, err := c.CreatePost(channel.ID, "", message)
			if err != nil {
				return fmt.Errorf("failed to create post: %w", err)
			}
			permalink := serverURL + "/" + team + "/pl/" + post.ID
			if jsonOut {
				return printJSON(cmd, map[string]string{"post_id": post.ID, "channel_id": post.ChannelID, "permalink": permalink})
			}
			fmt.Fprintln(cmd.OutOrStdout(), permalink)
			return nil
		},
	}
	cmd.Flags().StringVarP(&message, "message", "m", "", "текст сообщения (обязателен)")
	_ = cmd.MarkFlagRequired("message")
	return cmd
}
