package qa

import (
	"strings"
	"testing"
)

var testProjects = []DeployProject{
	{ID: 610, Name: "avatar", SkydeployID: "skyeng-avatar"},
	{ID: 623, Name: "gbrain", SkydeployID: "skydeploy-gbrain"},
	{ID: 700, Name: "avatar-admin", SkydeployID: "skyeng-avatar-admin"},
}

func TestResolveProjectByID(t *testing.T) {
	p, err := ResolveProject(testProjects, "623")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.Name != "gbrain" {
		t.Errorf("expected gbrain, got %+v", p)
	}
}

func TestResolveProjectByIDNotFound(t *testing.T) {
	_, err := ResolveProject(testProjects, "999")
	if err == nil || !strings.Contains(err.Error(), "999") {
		t.Errorf("expected not-found error with id, got: %v", err)
	}
}

func TestResolveProjectByNameCaseInsensitive(t *testing.T) {
	p, err := ResolveProject(testProjects, "AVATAR")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.ID != 610 {
		t.Errorf("expected id 610, got %+v", p)
	}
}

func TestResolveProjectBySkydeployID(t *testing.T) {
	p, err := ResolveProject(testProjects, "skydeploy-gbrain")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.ID != 623 {
		t.Errorf("expected id 623, got %+v", p)
	}
}

func TestResolveProjectNotFoundSuggests(t *testing.T) {
	_, err := ResolveProject(testProjects, "avat")
	if err == nil {
		t.Fatal("expected error for partial name")
	}
	// Подсказка перечисляет похожие проекты.
	if !strings.Contains(err.Error(), "avatar") || !strings.Contains(err.Error(), "avatar-admin") {
		t.Errorf("error must suggest similar projects, got: %v", err)
	}
}

func TestDeployProjectJobName(t *testing.T) {
	if got := (DeployProject{Name: "x", SkydeployID: "sky-x"}).JobName(); got != "sky-x" {
		t.Errorf("skydeployId must win, got %q", got)
	}
	if got := (DeployProject{Name: "x"}).JobName(); got != "x" {
		t.Errorf("name is the fallback, got %q", got)
	}
}
