package client

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCreatePost(t *testing.T) {
	var gotAuth, gotPath string
	var gotBody map[string]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"newpost1","channel_id":"chan1","root_id":"root1","message":"hi"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "tok")
	post, err := c.CreatePost("chan1", "root1", "hi")
	if err != nil {
		t.Fatalf("CreatePost error: %v", err)
	}
	if post.ID != "newpost1" {
		t.Errorf("post.ID = %q, want newpost1", post.ID)
	}
	if gotPath != "/api/v4/posts" {
		t.Errorf("path = %q, want /api/v4/posts", gotPath)
	}
	if gotAuth != "Bearer tok" {
		t.Errorf("auth = %q, want Bearer tok", gotAuth)
	}
	if gotBody["channel_id"] != "chan1" || gotBody["root_id"] != "root1" || gotBody["message"] != "hi" {
		t.Errorf("body = %#v, want channel_id/root_id/message set", gotBody)
	}
}
