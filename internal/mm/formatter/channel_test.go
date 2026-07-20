package formatter

import (
	"strings"
	"testing"

	"singularity-cli/internal/mm/client"
)

func channelPage() *client.Thread {
	return &client.Thread{
		Order: []string{"r3", "rep1", "r2", "r1"}, // API отдаёт новые первыми
		Posts: map[string]client.Post{
			"r1":   {ID: "r1", CreateAt: 100, UserID: "u1", Message: "старый корень", RootID: "", ChannelID: "ch1"},
			"r2":   {ID: "r2", CreateAt: 300, UserID: "u2", Message: "средний корень", RootID: "", ChannelID: "ch1"},
			"rep1": {ID: "rep1", CreateAt: 400, UserID: "u1", Message: "реплай", RootID: "r2", ChannelID: "ch1"},
			"r3":   {ID: "r3", CreateAt: 500, UserID: "u1", Message: "свежий корень", RootID: "", ChannelID: "ch1"},
		},
	}
}

func TestLatestRootsFiltersAndCaps(t *testing.T) {
	roots := LatestRoots(channelPage(), 2)
	if len(roots) != 2 || roots[0].ID != "r2" || roots[1].ID != "r3" {
		t.Fatalf("want [r2 r3] chronological, got %#v", roots)
	}
}

func TestLatestRootsCapAboveCount(t *testing.T) {
	roots := LatestRoots(channelPage(), 10)
	if len(roots) != 3 || roots[0].ID != "r1" || roots[2].ID != "r3" {
		t.Fatalf("want all 3 roots chronological, got %#v", roots)
	}
}

func TestFormatChannelPosts(t *testing.T) {
	users := map[string]client.User{
		"u1": {ID: "u1", Username: "sergey"},
		"u2": {ID: "u2", Username: "bot"},
	}
	out := FormatChannelPosts("town-square", LatestRoots(channelPage(), 2), users, "https://mm.example.com/myteam/pl/")

	for _, want := range []string{
		"# Channel town-square",
		"**@bot**",
		"средний корень",
		"свежий корень",
		"https://mm.example.com/myteam/pl/r3",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output must contain %q, got:\n%s", want, out)
		}
	}
	for _, banned := range []string{"старый корень", "реплай"} {
		if strings.Contains(out, banned) {
			t.Errorf("output must not contain %q, got:\n%s", banned, out)
		}
	}
}
