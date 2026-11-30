package root

import (
	"os"
	"os/exec"
	"testing"
)

func TestRankContributors(t *testing.T) {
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
	git("config", "user.name", "A & B")
	git("config", "user.email", "a@example.org")
	for _, path := range []string{"first", "second"} {
		if err := os.WriteFile(path, []byte("line\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", ".")
	git("commit", "-qm", "add two files")
	if err := os.WriteFile("first", []byte("edit\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("commit", "-qam", "replace a line")
	git("mv", "second", "renamed")
	git("commit", "-qm", "rename", "--author=Ren <r@example.org>")

	if err := os.Mkdir("subdir", 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir("subdir")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "A & B <a@example.org>\nRen <r@example.org>\n"},
		{[]string{"-voh"}, "A &amp; B &lt;a at the example dot orgs&gt;: +3 -1\nRen &lt;r at the example dot orgs&gt;: +0 -0\n"},
	} {
		out, err := execute(t, append([]string{"rank-contributors"}, tc.args...)...)
		if err != nil || out != tc.want {
			t.Errorf("rank-contributors %v: got %q, %v; want %q", tc.args, out, err, tc.want)
		}
	}
}
