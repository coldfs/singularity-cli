package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMMGetChannelHuman(t *testing.T) {
	ts, _, _, _ := fakeMM(t)
	out, _, err := runCLI(t, "mm", "get", ts.URL+"/myteam/channels/town-square", "-n", "2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"средний корень", "свежий корень", "/myteam/pl/r3", "@sergey"} {
		if !strings.Contains(out, want) {
			t.Errorf("output must contain %q, got:\n%s", want, out)
		}
	}
	for _, banned := range []string{"старый корень", "реплай в канале"} {
		if strings.Contains(out, banned) {
			t.Errorf("output must not contain %q, got:\n%s", banned, out)
		}
	}
}

func TestMMGetChannelJSON(t *testing.T) {
	ts, _, _, _ := fakeMM(t)
	t.Setenv("SINGULARITY_MM_TEAM_URL", ts.URL+"/myteam")
	out, _, err := runCLI(t, "--json", "mm", "get", "town-square", "-n", "2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		ChannelID string `json:"channel_id"`
		Channel   string `json:"channel"`
		Posts     []struct {
			ID        string `json:"id"`
			Author    string `json:"author"`
			Permalink string `json:"permalink"`
		} `json:"posts"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.ChannelID != "ch1" || got.Channel != "town-square" || len(got.Posts) != 2 {
		t.Fatalf("wrong channel json: %+v", got)
	}
	if got.Posts[1].ID != "r3" || got.Posts[1].Author != "sergey" || !strings.HasSuffix(got.Posts[1].Permalink, "/myteam/pl/r3") {
		t.Errorf("wrong last post: %+v", got.Posts[1])
	}
}

func TestMMGetLimitRejectedForThread(t *testing.T) {
	ts, _, _, _ := fakeMM(t)
	_, _, err := runCLI(t, "mm", "get", ts.URL+"/team/pl/root1", "-n", "5")
	if err == nil || !strings.Contains(err.Error(), "применим только") {
		t.Fatalf("expected limit-for-thread error, got: %v", err)
	}
}

func TestMMGetNonPositiveLimitRejected(t *testing.T) {
	ts, _, _, _ := fakeMM(t)
	_, _, err := runCLI(t, "mm", "get", ts.URL+"/myteam/channels/town-square", "-n", "0")
	if err == nil || !strings.Contains(err.Error(), "--limit") {
		t.Fatalf("expected non-positive limit error, got: %v", err)
	}
}
