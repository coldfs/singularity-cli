package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMMPostByChannelURL(t *testing.T) {
	ts, created, _, _ := fakeMM(t)
	out, _, err := runCLI(t, "mm", "post", ts.URL+"/myteam/channels/town-square", "-m", "отчёт готов")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(*created) != 1 {
		t.Fatalf("expected 1 created post, got %v", *created)
	}
	body := (*created)[0]
	if !strings.Contains(body, `"channel_id":"ch1"`) || !strings.Contains(body, `"root_id":""`) || !strings.Contains(body, "отчёт готов") {
		t.Errorf("post must go to channel ch1 without root, got %s", body)
	}
	if want := ts.URL + "/myteam/pl/new1"; !strings.Contains(out, want) {
		t.Errorf("stdout must contain permalink %q, got %q", want, out)
	}
}

func TestMMPostByChannelName(t *testing.T) {
	ts, created, _, _ := fakeMM(t)
	t.Setenv("SINGULARITY_MM_TEAM_URL", ts.URL+"/myteam")
	out, _, err := runCLI(t, "mm", "post", "town-square", "-m", "привет")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(*created) != 1 || !strings.Contains((*created)[0], `"channel_id":"ch1"`) {
		t.Errorf("post must go to channel ch1, got %v", *created)
	}
	if want := ts.URL + "/myteam/pl/new1"; !strings.Contains(out, want) {
		t.Errorf("stdout must contain permalink %q, got %q", want, out)
	}
}

func TestMMPostByNameWithoutTeamURL(t *testing.T) {
	_, _, _, _ = fakeMM(t)
	_, _, err := runCLI(t, "mm", "post", "town-square", "-m", "привет")
	if err == nil || !strings.Contains(err.Error(), "auth mm") {
		t.Errorf("expected not-configured hint, got: %v", err)
	}
}

func TestMMPostJSON(t *testing.T) {
	ts, _, _, _ := fakeMM(t)
	out, _, err := runCLI(t, "--json", "mm", "post", ts.URL+"/myteam/channels/town-square", "-m", "привет")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		PostID    string `json:"post_id"`
		ChannelID string `json:"channel_id"`
		Permalink string `json:"permalink"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.PostID != "new1" || got.ChannelID != "ch1" || got.Permalink != ts.URL+"/myteam/pl/new1" {
		t.Errorf("wrong post json: %+v", got)
	}
}
