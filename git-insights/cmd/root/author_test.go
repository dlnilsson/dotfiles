package root

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestAuthor(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "user.name", "Daniel Nilsson")
	git("config", "user.email", "d@example.org")
	git("commit", "-q", "--allow-empty", "-m", "first by daniel")
	git("commit", "-q", "--allow-empty", "-m", "by someone else", "--author=Other <o@example.org>")
	git("commit", "-q", "--allow-empty", "-m", "second by daniel")

	lines := func(out string) []string { return strings.Split(strings.TrimSpace(out), "\n") }

	out, err := execute(t, "author", "Daniel Nilsson")
	if err != nil {
		t.Fatal(err)
	}
	got := lines(out)
	if len(got) != 2 || !strings.Contains(got[0], "second by daniel") || !strings.Contains(got[1], "first by daniel") {
		t.Fatalf("author: got %q", got)
	}
	if strings.Contains(out, "someone else") {
		t.Fatalf("author: includes other author's commit:\n%s", out)
	}

	out, err = execute(t, "author", "Daniel Nilsson", "1")
	if err != nil {
		t.Fatal(err)
	}
	if got := lines(out); len(got) != 1 || !strings.Contains(got[0], "second by daniel") {
		t.Fatalf("author with count 1: got %q", got)
	}

	for _, args := range [][]string{{"author"}, {"author", "x", "0"}, {"author", "x", "1", "2"}} {
		if _, err := execute(t, args...); err == nil {
			t.Errorf("%v: expected error", args)
		}
	}
}
