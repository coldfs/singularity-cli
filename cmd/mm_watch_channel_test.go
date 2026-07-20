package cmd

import (
	"strings"
	"testing"
)

func TestMMWatchHistoryRejectedForThread(t *testing.T) {
	ts, _, _, _ := fakeMM(t)
	_, _, err := runCLI(t, "mm", "watch", ts.URL+"/team/pl/root1", "--history", "5")
	if err == nil || !strings.Contains(err.Error(), "применим только") {
		t.Fatalf("expected --history-for-thread error, got: %v", err)
	}
}

// Голое имя канала должно резолвиться через team_url из конфига (как в mm post).
// Имя no-such-channel фейк отдаёт с 404 — это доказывает, что имя ушло в
// канальную ветку с сервером из team_url, и тест не зависает в watch-петле.
func TestMMWatchBareChannelNameUsesTeamURL(t *testing.T) {
	ts, _, _, _ := fakeMM(t)
	t.Setenv("SINGULARITY_MM_TEAM_URL", ts.URL+"/myteam")
	_, _, err := runCLI(t, "mm", "watch", "no-such-channel", "--history", "1")
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("expected channel-mode resolve attempt (404 from fake), got: %v", err)
	}
}

func TestMMWatchBareChannelNameWithoutTeamURL(t *testing.T) {
	ts, _, _, _ := fakeMM(t)
	_ = ts
	_, _, err := runCLI(t, "mm", "watch", "cold-test-chanel")
	if err == nil || !strings.Contains(err.Error(), "Адрес team") {
		t.Fatalf("expected team-url-not-configured error, got: %v", err)
	}
}

func TestMMWatchNegativeHistoryRejected(t *testing.T) {
	ts, _, _, _ := fakeMM(t)
	_, _, err := runCLI(t, "mm", "watch", ts.URL+"/team/channels/town-square", "--history", "-1")
	if err == nil || !strings.Contains(err.Error(), "отрицательным") {
		t.Fatalf("expected negative-history error, got: %v", err)
	}
}
