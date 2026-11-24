package forge

import "testing"

func TestParseRef(t *testing.T) {
	r, err := ParseRef("github.com/golang/go")
	if err != nil {
		t.Fatal(err)
	}
	if r.Forge != "github" || r.Owner != "golang" || r.Name != "go" {
		t.Fatalf("unexpected repo: %+v", r)
	}
	if r.CloneURL != "https://github.com/golang/go.git" {
		t.Fatalf("unexpected clone url: %s", r.CloneURL)
	}
}

func TestCloneURLWithToken(t *testing.T) {
	got := CloneURLWithToken("https://github.com/golang/go.git", "ghp_test")
	if got != "https://x-access-token:ghp_test@github.com/golang/go.git" {
		t.Fatalf("unexpected auth url: %s", got)
	}
	if CloneURLWithToken("https://github.com/golang/go.git", "") != "https://github.com/golang/go.git" {
		t.Fatal("expected unchanged url without token")
	}
}
