package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMMReactAdd(t *testing.T) {
	ts, _, _, reactions := fakeMM(t)
	_, errOut, err := runCLI(t, "mm", "react", ts.URL+"/team/pl/root1", ":fire:")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(*reactions) != 1 {
		t.Fatalf("expected one reaction request, got %v", *reactions)
	}
	got := (*reactions)[0]
	for _, want := range []string{`"user_id":"u1"`, `"post_id":"root1"`, `"emoji_name":"fire"`} {
		if !strings.Contains(got, want) {
			t.Errorf("reaction request must contain %s, got %s", want, got)
		}
	}
	if !strings.Contains(errOut, "root1") || !strings.Contains(errOut, "fire") {
		t.Errorf("confirmation must mention post and emoji, got %s", errOut)
	}
}

func TestMMReactRemove(t *testing.T) {
	ts, _, _, reactions := fakeMM(t)
	_, errOut, err := runCLI(t, "mm", "react", ts.URL+"/team/pl/root1", "fire", "--remove")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(*reactions) != 1 || (*reactions)[0] != "DELETE u1/root1/fire" {
		t.Fatalf("expected one DELETE reaction, got %v", *reactions)
	}
	if !strings.Contains(errOut, "Removed") {
		t.Errorf("confirmation must mention removal, got %s", errOut)
	}
}

func TestMMReactJSON(t *testing.T) {
	ts, _, _, _ := fakeMM(t)
	out, _, err := runCLI(t, "--json", "mm", "react", ts.URL+"/team/pl/root1", "fire")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		PostID string `json:"post_id"`
		Emoji  string `json:"emoji"`
		Action string `json:"action"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.PostID != "root1" || got.Emoji != "fire" || got.Action != "added" {
		t.Errorf("wrong react json: %+v", got)
	}
}

func TestMMReactEmptyEmoji(t *testing.T) {
	ts, _, _, reactions := fakeMM(t)
	_, _, err := runCLI(t, "mm", "react", ts.URL+"/team/pl/root1", "::")
	if err == nil || !strings.Contains(err.Error(), "эмодзи") {
		t.Fatalf("expected empty-emoji error, got: %v", err)
	}
	if len(*reactions) != 0 {
		t.Errorf("no requests expected for empty emoji, got %v", *reactions)
	}
}
