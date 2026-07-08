package cmd

import (
	"testing"

	"singularity-cli/internal/mm/client"
)

func TestReplyTarget(t *testing.T) {
	thread := &client.Thread{
		Order: []string{"p2", "p1"},
		Posts: map[string]client.Post{
			"p1": {ID: "p1", RootID: "", ChannelID: "chan1"},
			"p2": {ID: "p2", RootID: "p1", ChannelID: "chan1"},
		},
	}
	channelID, rootID, err := replyTarget(thread)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if channelID != "chan1" || rootID != "p1" {
		t.Errorf("got (%q, %q), want (chan1, p1)", channelID, rootID)
	}
}

func TestReplyTargetDeterministicOnMultipleRoots(t *testing.T) {
	// Malformed thread with two RootID=="" posts. replyTarget must deterministically
	// pick the earliest by create_at (ties by id), regardless of map order.
	thread := &client.Thread{
		Order: []string{"pLate", "pEarly"},
		Posts: map[string]client.Post{
			"pEarly": {ID: "pEarly", CreateAt: 100, RootID: "", ChannelID: "chanE"},
			"pLate":  {ID: "pLate", CreateAt: 200, RootID: "", ChannelID: "chanL"},
		},
	}
	// Run repeatedly: Go randomizes map iteration, so a nondeterministic impl
	// would eventually disagree.
	for i := 0; i < 50; i++ {
		channelID, rootID, err := replyTarget(thread)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if rootID != "pEarly" || channelID != "chanE" {
			t.Fatalf("got (%q, %q), want (chanE, pEarly)", channelID, rootID)
		}
	}
}

func TestReplyTargetNoRoot(t *testing.T) {
	thread := &client.Thread{
		Order: []string{"p2"},
		Posts: map[string]client.Post{
			"p2": {ID: "p2", RootID: "p1", ChannelID: "chan1"},
		},
	}
	if _, _, err := replyTarget(thread); err == nil {
		t.Error("expected error when no root post is present")
	}
}
