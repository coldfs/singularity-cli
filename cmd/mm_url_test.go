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
