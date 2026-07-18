package cmd

import "testing"

func TestParseThreadURL(t *testing.T) {
	cases := []struct {
		name       string
		in         string
		wantServer string
		wantPost   string
		wantErr    bool
	}{
		{"permalink", "https://mm.example.com/team/pl/abc123", "https://mm.example.com", "abc123", false},
		{"trailing slash", "https://mm.example.com/team/pl/abc123/", "https://mm.example.com", "abc123", false},
		{"no path", "https://mm.example.com", "https://mm.example.com", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, post, err := parseThreadURL(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got server=%q post=%q", server, post)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if server != tc.wantServer || post != tc.wantPost {
				t.Errorf("got (%q, %q), want (%q, %q)", server, post, tc.wantServer, tc.wantPost)
			}
		})
	}
}

func TestParseChannelURL(t *testing.T) {
	cases := []struct {
		name        string
		in          string
		wantServer  string
		wantTeam    string
		wantChannel string
		wantErr     bool
	}{
		{"channel url", "https://mm.example.com/myteam/channels/town-square", "https://mm.example.com", "myteam", "town-square", false},
		{"trailing slash", "https://mm.example.com/myteam/channels/town-square/", "https://mm.example.com", "myteam", "town-square", false},
		{"permalink instead of channel", "https://mm.example.com/myteam/pl/abc123", "", "", "", true},
		{"no path", "https://mm.example.com", "", "", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, team, channel, err := parseChannelURL(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got server=%q team=%q channel=%q", server, team, channel)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if server != tc.wantServer || team != tc.wantTeam || channel != tc.wantChannel {
				t.Errorf("got (%q, %q, %q), want (%q, %q, %q)", server, team, channel, tc.wantServer, tc.wantTeam, tc.wantChannel)
			}
		})
	}
}

func TestParseTeamURL(t *testing.T) {
	cases := []struct {
		name       string
		in         string
		wantServer string
		wantTeam   string
		wantErr    bool
	}{
		{"team url", "https://mm.example.com/myteam", "https://mm.example.com", "myteam", false},
		{"trailing slash", "https://mm.example.com/myteam/", "https://mm.example.com", "myteam", false},
		{"no team", "https://mm.example.com", "", "", true},
		{"extra path", "https://mm.example.com/myteam/channels", "", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, team, err := parseTeamURL(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got server=%q team=%q", server, team)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if server != tc.wantServer || team != tc.wantTeam {
				t.Errorf("got (%q, %q), want (%q, %q)", server, team, tc.wantServer, tc.wantTeam)
			}
		})
	}
}
