package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMMDeleteOwn(t *testing.T) {
	ts, _, deleted, _ := fakeMM(t)
	_, errOut, err := runCLI(t, "mm", "delete", ts.URL+"/team/pl/root1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(*deleted) != 1 || (*deleted)[0] != "root1" {
		t.Errorf("expected DELETE of root1, got %v", *deleted)
	}
	if !strings.Contains(errOut, "root1") {
		t.Errorf("confirmation must mention post id, got %s", errOut)
	}
}

func TestMMDeleteJSON(t *testing.T) {
	ts, _, deleted, _ := fakeMM(t)
	out, _, err := runCLI(t, "--json", "mm", "delete", ts.URL+"/team/pl/root1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		PostID string `json:"post_id"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.PostID != "root1" {
		t.Errorf("wrong delete json: %+v", got)
	}
	if len(*deleted) != 1 {
		t.Errorf("expected one DELETE, got %v", *deleted)
	}
}

func TestMMDeleteForeign(t *testing.T) {
	ts, _, deleted, _ := fakeMM(t)
	_, _, err := runCLI(t, "mm", "delete", ts.URL+"/team/pl/reply1")
	if err == nil || !strings.Contains(err.Error(), "чужой") {
		t.Fatalf("expected foreign-post error, got: %v", err)
	}
	if len(*deleted) != 0 {
		t.Errorf("foreign post must not be deleted, got %v", *deleted)
	}
}

func TestMMDeleteAPIError(t *testing.T) {
	ts, _, deleted, _ := fakeMM(t)
	_, _, err := runCLI(t, "mm", "delete", ts.URL+"/team/pl/err1")
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("expected API error, got: %v", err)
	}
	if len(*deleted) != 0 {
		t.Errorf("failed DELETE must not be recorded, got %v", *deleted)
	}
}
