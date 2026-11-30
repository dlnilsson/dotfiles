package root

import (
	"bytes"
	"strings"
	"testing"
)

func execute(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := New()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestRoot_RegistersCommands(t *testing.T) {
	out, err := execute(t, "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"rank-contributors", "mrs", "approvals", "reviews", "unapproved", "author", "find-mr", "completion", "--directory"} {
		if !strings.Contains(out, want) {
			t.Fatalf("help missing %q:\n%s", want, out)
		}
	}
	for _, hidden := range []string{"open-url", "list-rows", "describe"} {
		if strings.Contains(out, hidden) {
			t.Fatalf("help lists hidden command %q:\n%s", hidden, out)
		}
	}
}

func TestRoot_RejectsBadArguments(t *testing.T) {
	cases := [][]string{
		{"approvals", "abc"},
		{"approvals", "0"},
		{"approvals", "1", "2"},
		{"approvals", "--timeline"},
		{"reviews", "--csv", "--timeline"},
		{"unapproved", "-5"},
		{"mrs", "a", "b"},
		{"find-mr"},
		{"find-mr", "zzzzzzz"},
		{"find-mr", "abc"},
		{"find-mr", "a1b2c3d", "x"},
		{"stray"},
	}
	for _, args := range cases {
		if _, err := execute(t, args...); err == nil {
			t.Errorf("%v: expected error", args)
		}
	}
}

func TestRoot_GitHubAliases(t *testing.T) {
	for alias, name := range map[string]string{"find-pr": "find-mr", "prs": "mrs"} {
		out, err := execute(t, alias, "--help")
		if err != nil {
			t.Fatalf("%s: %v", alias, err)
		}
		if want := name + ", " + alias; !strings.Contains(out, want) {
			t.Fatalf("%s: help missing aliases %q:\n%s", alias, want, out)
		}
	}
}
