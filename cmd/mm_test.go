package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

const mmThreadFixture = `{
  "order": ["root1", "reply1"],
  "posts": {
    "root1":  {"id": "root1", "create_at": 100, "user_id": "u1", "message": "Корневое сообщение", "root_id": "", "channel_id": "ch1"},
    "reply1": {"id": "reply1", "create_at": 200, "user_id": "u2", "message": "Ответ в тред", "root_id": "root1", "channel_id": "ch1"}
  }
}`

func fakeMM(t *testing.T) (*httptest.Server, *[]string, *[]string) {
	t.Helper()
	clearServiceEnv(t)
	var created, deleted []string
	posts := map[string]string{
		"root1":  `{"id":"root1","create_at":100,"user_id":"u1","message":"Корневое сообщение","root_id":"","channel_id":"ch1"}`,
		"reply1": `{"id":"reply1","create_at":200,"user_id":"u2","message":"Ответ в тред","root_id":"root1","channel_id":"ch1"}`,
		"err1":   `{"id":"err1","create_at":300,"user_id":"u1","message":"Не удаляется","root_id":"","channel_id":"ch1"}`,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v4/posts/{id}/thread", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(mmThreadFixture))
	})
	mux.HandleFunc("GET /api/v4/posts/{id}", func(w http.ResponseWriter, r *http.Request) {
		post, ok := posts[r.PathValue("id")]
		if !ok {
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
			return
		}
		w.Write([]byte(post))
	})
	mux.HandleFunc("GET /api/v4/users/me", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id":"u1","username":"sergey"}`))
	})
	mux.HandleFunc("DELETE /api/v4/posts/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") == "err1" {
			http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
			return
		}
		deleted = append(deleted, r.PathValue("id"))
		w.Write([]byte(`{"status":"OK"}`))
	})
	mux.HandleFunc("POST /api/v4/users/ids", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"id":"u1","username":"sergey"},{"id":"u2","username":"bot"}]`))
	})
	mux.HandleFunc("GET /api/v4/teams/name/{team}/channels/name/{name}", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id":"ch1","name":"` + r.PathValue("name") + `"}`))
	})
	mux.HandleFunc("POST /api/v4/posts", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		created = append(created, string(b))
		w.Write([]byte(`{"id":"new1","create_at":300,"user_id":"u1","message":"ок","root_id":"root1","channel_id":"ch1"}`))
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	t.Setenv("SINGULARITY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("SINGULARITY_MM_TOKEN", "mm-token")
	return ts, &created, &deleted
}

func TestMMGetHuman(t *testing.T) {
	ts, _, _ := fakeMM(t)
	out, _, err := runCLI(t, "mm", "get", ts.URL+"/team/pl/root1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"Корневое сообщение", "Ответ в тред", "sergey"} {
		if !strings.Contains(out, want) {
			t.Errorf("output must contain %q, got:\n%s", want, out)
		}
	}
}

func TestMMGetJSON(t *testing.T) {
	ts, _, _ := fakeMM(t)
	out, _, err := runCLI(t, "--json", "mm", "get", ts.URL+"/team/pl/root1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		RootID string `json:"root_id"`
		Posts  []struct {
			ID     string `json:"id"`
			Author string `json:"author"`
		} `json:"posts"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.RootID != "root1" || len(got.Posts) != 2 || got.Posts[0].Author != "sergey" {
		t.Errorf("wrong get json: %+v", got)
	}
}

func TestMMReply(t *testing.T) {
	ts, created, _ := fakeMM(t)
	_, errOut, err := runCLI(t, "mm", "reply", ts.URL+"/team/pl/reply1", "-m", "сделано")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(*created) != 1 || !strings.Contains((*created)[0], `"root_id":"root1"`) || !strings.Contains((*created)[0], "сделано") {
		t.Errorf("reply must post to root1, got %v", *created)
	}
	if !strings.Contains(errOut, "new1") {
		t.Errorf("confirmation must mention post id, got %s", errOut)
	}
}

func TestMMNotConfigured(t *testing.T) {
	clearServiceEnv(t)
	t.Setenv("SINGULARITY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	_, _, err := runCLI(t, "mm", "get", "https://mm.example.com/team/pl/x1")
	if err == nil || !strings.Contains(err.Error(), "auth mm") {
		t.Errorf("expected not-configured error, got: %v", err)
	}
}
