package forge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func mockGitHubCLI(t *testing.T, script string, fixtures map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range fixtures {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(dir, "calls")
	script = "#!/bin/sh\nset -eu\nprintf '%s\\n' \"$@\" >> \"$GH_TEST_LOG\"\n" + script
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GH_TEST_LOG", log)
	t.Setenv("GH_TEST_FIXTURES", dir)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func gitHubTestPage(t *testing.T, nodes []gitHubPullNode, cursor string) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"data": map[string]any{"repository": map[string]any{
			"pullRequests": gitHubConnection[gitHubPullNode]{
				Nodes: nodes, PageInfo: gitHubPageInfo{HasNextPage: cursor != "", EndCursor: cursor},
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestGitHubProjectAndDescription(t *testing.T) {
	log := mockGitHubCLI(t, `
case "$1 $2" in
  "api repos/{owner}/{repo}") cat "$GH_TEST_FIXTURES/project" ;;
  "pr view") cat "$GH_TEST_FIXTURES/description" ;;
  *) exit 1 ;;
esac
`, map[string]string{
		"project":     `{"full_name":"owner/repo"}`,
		"description": `{"body":"# Description\n\nDetails."}`,
	})
	project, err := (gitHub{}).Project()
	if err != nil || project != "owner/repo" {
		t.Fatalf("project = %q, err %v", project, err)
	}
	url := "https://github.com/owner/repo/pull/42"
	body, err := (gitHub{}).Description(url)
	if err != nil || body != "# Description\n\nDetails." {
		t.Fatalf("description = %q, err %v", body, err)
	}
	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(calls), "pr\nview\n"+url+"\n--json\nbody\n") {
		t.Errorf("description command: %s", calls)
	}
}

func TestGitHubOpenMergeRequests(t *testing.T) {
	first := `{"data":{"repository":{"pullRequests":{
		"nodes":[{"id":"PR_42","number":42,"title":"Fix","url":"https://github.com/o/r/pull/42","isDraft":true,
			"author":{"name":"Ann","login":"ann","email":"ann@example.com"},
			"reviewRequests":{"nodes":[
				{"requestedReviewer":{"name":"Bob","login":"bob"}},
				{"requestedReviewer":{"name":"Core","slug":"core"}},
				{"requestedReviewer":{"login":"review-bot"}},
				{"requestedReviewer":null}]},
			"latestOpinionatedReviews":{"nodes":[{"state":"APPROVED","author":{"login":"bob"}}]}}],
		"pageInfo":{"hasNextPage":true,"endCursor":"next"}}}}}`
	log := mockGitHubCLI(t, `
case "$*" in
  *"states: OPEN"*)
    case "$*" in
      *"endCursor=next"*) cat "$GH_TEST_FIXTURES/second" ;;
      *) cat "$GH_TEST_FIXTURES/first" ;;
    esac ;;
  *) exit 1 ;;
esac
`, map[string]string{
		"first":  first,
		"second": gitHubTestPage(t, []gitHubPullNode{{Number: 43, Author: gitHubPerson{Login: "cid"}}}, ""),
	})
	got, err := (gitHub{}).OpenMergeRequests()
	if err != nil {
		t.Fatal(err)
	}
	want := []MergeRequest{
		{Number: 42, Ref: "#42", Title: "Fix", URL: "https://github.com/o/r/pull/42", Draft: true,
			Author:    Person{Name: "Ann", Username: "ann", Emails: []string{"ann@example.com"}},
			Reviewers: []Person{{Name: "Bob", Username: "bob"}, {Name: "Core", Username: "core"}, {Username: "review-bot"}},
			Approved:  true, Approvers: []string{"bob"}},
		{Number: 43, Ref: "#43", Author: Person{Username: "cid"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(calls), "owner={owner}") != 2 || !strings.Contains(string(calls), "name={repo}") {
		t.Errorf("repository fields missing: %s", calls)
	}
}

func TestGitHubApprovals(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		reviews   string
		approvers []string
		approved  bool
	}{
		{"self only", `[{"state":"APPROVED","author":{"login":"ANN"}}]`, []string{"ANN"}, false},
		{"current approvals", `[
			{"state":"APPROVED","author":{"login":"bob"}},
			{"state":"APPROVED","author":{"login":"BOB"}},
			{"state":"CHANGES_REQUESTED","author":{"login":"cid"}},
			{"state":"COMMENTED","author":{"login":"dan"}},
			{"state":"DISMISSED","author":{"login":"eve"}},
			{"state":"PENDING","author":{"login":"fred"}},
			{"state":"APPROVED","author":null},
			{"state":"APPROVED","author":{"login":""}}
		]`, []string{"bob"}, true},
		{"no reviews", `[]`, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var n gitHubPullNode
			if err := json.Unmarshal([]byte(`{"author":{"login":"ann"},"latestOpinionatedReviews":{"nodes":`+tc.reviews+`}}`), &n); err != nil {
				t.Fatal(err)
			}
			mr, skip, err := n.mergeRequest("")
			if err != nil || skip || mr.Approved != tc.approved || !slices.Equal(mr.Approvers, tc.approvers) {
				t.Errorf("got %+v, skip %v, err %v", mr, skip, err)
			}
		})
	}
}

func TestGitHubMergedMergeRequests(t *testing.T) {
	for _, stopEarly := range []bool{false, true} {
		t.Run(map[bool]string{false: "all pages", true: "early stop"}[stopEarly], func(t *testing.T) {
			date := func(day int) time.Time { return time.Date(2026, 11, day, 10, 0, 0, 0, time.UTC) }
			node := func(number, merged, updated int) gitHubPullNode {
				return gitHubPullNode{Number: number, MergedAt: date(merged), UpdatedAt: date(updated)}
			}
			release := node(99, 12, 13)
			release.Labels.Nodes = []gitHubLabel{{Name: "Release"}}
			log := mockGitHubCLI(t, `
case "$*" in
  *"states: MERGED"*)
    case "$*" in
      *"endCursor=third"*) cat "$GH_TEST_FIXTURES/third" ;;
      *"endCursor=second"*) cat "$GH_TEST_FIXTURES/second" ;;
      *) cat "$GH_TEST_FIXTURES/first" ;;
    esac ;;
  *) exit 1 ;;
esac
`, map[string]string{
				"first":  gitHubTestPage(t, []gitHubPullNode{node(1, 1, 20), release, node(10, 10, 10)}, "second"),
				"second": gitHubTestPage(t, []gitHubPullNode{node(5, 5, 6)}, "third"),
				"third":  gitHubTestPage(t, []gitHubPullNode{node(3, 3, 3)}, ""),
			})
			var numbers []int
			for mr, err := range (gitHub{}).MergedMergeRequests("Release") {
				if err != nil {
					t.Fatal(err)
				}
				numbers = append(numbers, mr.Number)
				if !mr.MergedAt.Equal(date(mr.Number)) || mr.Ref != "#"+strconv.Itoa(mr.Number) {
					t.Errorf("merged request = %+v", mr)
				}
				if stopEarly {
					break
				}
			}
			want := []int{10, 5, 3, 1}
			if stopEarly {
				want = want[:1]
			}
			if !slices.Equal(numbers, want) {
				t.Errorf("numbers = %v, want %v", numbers, want)
			}
			calls, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			if stopEarly && strings.Contains(string(calls), "endCursor=second") {
				t.Error("fetched another page after caller stopped")
			}
		})
	}
}

func TestGitHubNestedPagination(t *testing.T) {
	mockGitHubCLI(t, `
case "$*" in
  *"labels(first: 100, after:"*) cat "$GH_TEST_FIXTURES/labels" ;;
  *"reviewRequests(first: 100, after:"*) cat "$GH_TEST_FIXTURES/requests" ;;
  *"latestOpinionatedReviews(first: 100, after:"*) cat "$GH_TEST_FIXTURES/reviews" ;;
  *) exit 1 ;;
esac
`, map[string]string{
		"labels":   `{"data":{"node":{"labels":{"nodes":[{"name":"Release"}]}}}}`,
		"requests": `{"data":{"node":{"reviewRequests":{"nodes":[{"requestedReviewer":{"name":"Bob","login":"bob"}}]}}}}`,
		"reviews":  `{"data":{"node":{"latestOpinionatedReviews":{"nodes":[{"state":"APPROVED","author":{"login":"bob"}}]}}}}`,
	})
	next := gitHubPageInfo{HasNextPage: true, EndCursor: "more"}
	n := gitHubPullNode{
		ID: "PR_42", Number: 42, Author: gitHubPerson{Login: "ann"},
		ReviewRequests: gitHubConnection[gitHubReviewRequest]{
			Nodes: []gitHubReviewRequest{{RequestedReviewer: &gitHubPerson{Login: "cid"}}}, PageInfo: next,
		},
		LatestOpinionatedReviews: gitHubConnection[gitHubReview]{
			Nodes: []gitHubReview{{State: "APPROVED", Author: &gitHubPerson{Login: "ann"}}}, PageInfo: next,
		},
		Labels: gitHubConnection[gitHubLabel]{Nodes: []gitHubLabel{{Name: "Release candidate"}}, PageInfo: next},
	}
	mr, skip, err := n.mergeRequest("")
	if err != nil || skip || !mr.Approved || !slices.Equal(mr.Approvers, []string{"ann", "bob"}) ||
		!reflect.DeepEqual(mr.Reviewers, []Person{{Username: "cid"}, {Name: "Bob", Username: "bob"}}) {
		t.Fatalf("got %+v, skip %v, err %v", mr, skip, err)
	}
	if _, skip, err := n.mergeRequest("Release"); err != nil || !skip {
		t.Fatalf("label overflow: skip %v, err %v", skip, err)
	}
	n.Labels.PageInfo.HasNextPage = false
	if _, skip, err := n.mergeRequest("Release"); err != nil || skip {
		t.Fatalf("exact label match: skip %v, err %v", skip, err)
	}
}

func TestGitHubErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		output string
		script string
		want   string
	}{
		{"GraphQL", `{"errors":[{"message":"boom"}]}`, "", "gh: GitHub request failed: boom"},
		{"missing repository", `{"data":{"repository":null}}`, "", "gh: project not found"},
		{"malformed", `{`, "", "gh: parse pull requests:"},
		{"CLI failure", "", "echo 'denied' >&2; exit 1", "denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := tc.script
			if script == "" {
				script = `cat "$GH_TEST_FIXTURES/response"`
			}
			mockGitHubCLI(t, script, map[string]string{"response": tc.output})
			if _, err := (gitHub{}).OpenMergeRequests(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("open error = %v, want %q", err, tc.want)
			}
			count := 0
			for _, err := range (gitHub{}).MergedMergeRequests("") {
				count++
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("merged error = %v, want %q", err, tc.want)
				}
			}
			if count != 1 {
				t.Errorf("yielded %d errors, want 1", count)
			}
		})
	}
}
