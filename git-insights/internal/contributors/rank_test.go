package contributors

import (
	"os"
	"os/exec"
	"slices"
	"testing"
)

func TestProgressUsesTheSameHistoryAsTheRanking(t *testing.T) {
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
	git("config", "user.name", "Alice")
	git("config", "user.email", "alice@example.org")
	git("commit", "-qm", "outside selected path", "--allow-empty")
	if err := os.WriteFile("selected", []byte("one\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "selected")
	git("commit", "-qm", "one selected commit")

	var updates []Progress
	var advancedHEAD bool
	ranks, err := Rank(t.Context(), func(p Progress) {
		updates = append(updates, p)
		if p.Total > 0 && !advancedHEAD {
			advancedHEAD = true
			git("rm", "-q", "selected")
			git("commit", "-qm", "advance HEAD after counting")
		}
	}, "selected")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(updates, Progress{Total: 1}) || updates[len(updates)-1] != (Progress{Scanned: 1, Total: 1}) {
		t.Fatalf("progress for selected path: %v", updates)
	}
	if len(ranks) != 1 || ranks[0].Insertions != 1 || ranks[0].Deletions != 0 {
		t.Fatalf("ranking for original HEAD: %v", ranks)
	}
}
