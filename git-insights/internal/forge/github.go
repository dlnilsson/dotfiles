package forge

import (
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"
	"time"
)

// gitHub implements Forge with the gh CLI.
type gitHub struct{}

const gitHubRequestedReviewerFields = `requestedReviewer {
  ... on User { name login }
  ... on Bot { login }
  ... on Mannequin { name login }
  ... on Team { name slug }
  ... on EnterpriseTeam { name slug }
}`

const gitHubPullFields = `
        id number title url isDraft mergedAt updatedAt
        author { login ... on User { name email } }
        reviewRequests(first: 100) {
          nodes { ` + gitHubRequestedReviewerFields + ` }
          pageInfo { hasNextPage endCursor }
        }
        latestOpinionatedReviews(first: 100) {
          nodes { state author { login } }
          pageInfo { hasNextPage endCursor }
        }
        labels(first: 100) {
          nodes { name }
          pageInfo { hasNextPage endCursor }
        }`

const gitHubPullQuery = `
query($owner: String!, $name: String!, $endCursor: String) {
  repository(owner: $owner, name: $name) {
    pullRequests(states: %s, orderBy: {field: UPDATED_AT, direction: DESC},
                 first: 100, after: $endCursor) {
      nodes {` + gitHubPullFields + `
      }
      pageInfo { hasNextPage endCursor }
    }
  }
}`

type gitHubPageInfo struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

type gitHubConnection[T any] struct {
	Nodes    []T            `json:"nodes"`
	PageInfo gitHubPageInfo `json:"pageInfo"`
}

type gitHubPerson struct {
	Name  string `json:"name"`
	Login string `json:"login"`
	Email string `json:"email"`
	Slug  string `json:"slug"`
}

func (p gitHubPerson) person() Person {
	person := Person{Name: p.Name, Username: p.Login}
	if person.Username == "" {
		person.Username = p.Slug
	}
	if p.Email != "" {
		person.Emails = []string{p.Email}
	}
	return person
}

type gitHubReviewRequest struct {
	RequestedReviewer *gitHubPerson `json:"requestedReviewer"`
}

type gitHubReview struct {
	State  string        `json:"state"`
	Author *gitHubPerson `json:"author"`
}

type gitHubLabel struct {
	Name string `json:"name"`
}

type gitHubPullNode struct {
	ID                       string                                `json:"id"`
	Number                   int                                   `json:"number"`
	Title                    string                                `json:"title"`
	URL                      string                                `json:"url"`
	IsDraft                  bool                                  `json:"isDraft"`
	MergedAt                 time.Time                             `json:"mergedAt"`
	UpdatedAt                time.Time                             `json:"updatedAt"`
	Author                   gitHubPerson                          `json:"author"`
	ReviewRequests           gitHubConnection[gitHubReviewRequest] `json:"reviewRequests"`
	LatestOpinionatedReviews gitHubConnection[gitHubReview]        `json:"latestOpinionatedReviews"`
	Labels                   gitHubConnection[gitHubLabel]         `json:"labels"`
}

type gitHubErrors struct {
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func (e gitHubErrors) err() error {
	if len(e.Errors) > 0 {
		return errors.New("gh: GitHub request failed: " + e.Errors[0].Message)
	}
	return nil
}

func (gitHub) Project() (string, error) {
	out, err := runCommand("gh", "api", "repos/{owner}/{repo}")
	if err != nil {
		return "", err
	}
	var project struct {
		FullName string `json:"full_name"`
	}
	if err := json.Unmarshal(out, &project); err != nil {
		return "", fmt.Errorf("gh: parse project: %w", err)
	}
	if project.FullName == "" {
		return "", errors.New("gh: project not found")
	}
	return project.FullName, nil
}

func gitHubPullPage(state, cursor string) (gitHubConnection[gitHubPullNode], error) {
	args := []string{"api", "graphql",
		"-F", "owner={owner}", "-F", "name={repo}",
		"-f", "query=" + fmt.Sprintf(gitHubPullQuery, state),
	}
	if cursor != "" {
		args = append(args, "-f", "endCursor="+cursor)
	}
	out, err := runCommand("gh", args...)
	if err != nil {
		return gitHubConnection[gitHubPullNode]{}, err
	}
	var page struct {
		gitHubErrors
		Data struct {
			Repository *struct {
				PullRequests gitHubConnection[gitHubPullNode] `json:"pullRequests"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out, &page); err != nil {
		return gitHubConnection[gitHubPullNode]{}, fmt.Errorf("gh: parse pull requests: %w", err)
	}
	if err := page.err(); err != nil {
		return gitHubConnection[gitHubPullNode]{}, err
	}
	if page.Data.Repository == nil {
		return gitHubConnection[gitHubPullNode]{}, errors.New("gh: project not found")
	}
	return page.Data.Repository.PullRequests, nil
}

// completeGitHubConnection fetches overflow pages of a pull request's nested
// connection, so approvals, requested reviewers and labels are not truncated.
func completeGitHubConnection[T any](id, field, selection string, connection gitHubConnection[T]) ([]T, error) {
	nodes := connection.Nodes
	for connection.PageInfo.HasNextPage {
		query := `query($id: ID!, $endCursor: String) {
  node(id: $id) { ... on PullRequest {
    ` + field + `(first: 100, after: $endCursor) {
      nodes { ` + selection + ` }
      pageInfo { hasNextPage endCursor }
    }
  } }
}`
		out, err := runCommand("gh", "api", "graphql", "-f", "query="+query,
			"-f", "id="+id, "-f", "endCursor="+connection.PageInfo.EndCursor)
		if err != nil {
			return nil, err
		}
		var page struct {
			gitHubErrors
			Data struct {
				Node map[string]json.RawMessage `json:"node"`
			} `json:"data"`
		}
		if err := json.Unmarshal(out, &page); err != nil {
			return nil, fmt.Errorf("gh: parse %s: %w", field, err)
		}
		if err := page.err(); err != nil {
			return nil, err
		}
		if page.Data.Node == nil {
			return nil, errors.New("gh: pull request not found")
		}
		var next gitHubConnection[T]
		if err := json.Unmarshal(page.Data.Node[field], &next); err != nil {
			return nil, fmt.Errorf("gh: parse %s: %w", field, err)
		}
		connection = next
		nodes = append(nodes, connection.Nodes...)
	}
	return nodes, nil
}

func (n gitHubPullNode) mergeRequest(skipLabel string) (MergeRequest, bool, error) {
	if skipLabel != "" {
		labels, err := completeGitHubConnection(n.ID, "labels", "name", n.Labels)
		if err != nil {
			return MergeRequest{}, false, err
		}
		if slices.ContainsFunc(labels, func(l gitHubLabel) bool { return l.Name == skipLabel }) {
			return MergeRequest{}, true, nil
		}
	}
	requests, err := completeGitHubConnection(n.ID, "reviewRequests",
		gitHubRequestedReviewerFields, n.ReviewRequests)
	if err != nil {
		return MergeRequest{}, false, err
	}
	reviews, err := completeGitHubConnection(n.ID, "latestOpinionatedReviews",
		"state author { login }", n.LatestOpinionatedReviews)
	if err != nil {
		return MergeRequest{}, false, err
	}
	mr := MergeRequest{
		Number: n.Number, Ref: "#" + strconv.Itoa(n.Number),
		Title: n.Title, URL: n.URL, Draft: n.IsDraft, MergedAt: n.MergedAt,
		Author: n.Author.person(),
	}
	for _, r := range requests {
		if r.RequestedReviewer != nil {
			mr.Reviewers = append(mr.Reviewers, r.RequestedReviewer.person())
		}
	}
	for _, r := range reviews {
		if r.State != "APPROVED" || r.Author == nil || r.Author.Login == "" ||
			slices.ContainsFunc(mr.Approvers, func(login string) bool { return strings.EqualFold(login, r.Author.Login) }) {
			continue
		}
		mr.Approvers = append(mr.Approvers, r.Author.Login)
		if !strings.EqualFold(r.Author.Login, mr.Author.Username) {
			mr.Approved = true
		}
	}
	return mr, false, nil
}

func (gitHub) OpenMergeRequests() ([]MergeRequest, error) {
	var result []MergeRequest
	var cursor string
	for {
		page, err := gitHubPullPage("OPEN", cursor)
		if err != nil {
			return nil, err
		}
		for _, n := range page.Nodes {
			mr, _, err := n.mergeRequest("")
			if err != nil {
				return nil, err
			}
			result = append(result, mr)
		}
		if !page.PageInfo.HasNextPage {
			return result, nil
		}
		cursor = page.PageInfo.EndCursor
	}
}

func (gitHub) MergedMergeRequests(skipLabel string) iter.Seq2[MergeRequest, error] {
	return func(yield func(MergeRequest, error) bool) {
		var pending []gitHubPullNode
		var cursor string
		for {
			page, err := gitHubPullPage("MERGED", cursor)
			if err != nil {
				yield(MergeRequest{}, err)
				return
			}
			pending = append(pending, page.Nodes...)
			slices.SortStableFunc(pending, func(a, b gitHubPullNode) int {
				return b.MergedAt.Compare(a.MergedAt)
			})
			// GitHub cannot sort by mergedAt. Since updatedAt >= mergedAt,
			// unseen pages cannot precede merges newer than this boundary.
			var boundary time.Time
			if page.PageInfo.HasNextPage && len(page.Nodes) > 0 {
				boundary = page.Nodes[len(page.Nodes)-1].UpdatedAt
			}
			count := 0
			for _, n := range pending {
				if page.PageInfo.HasNextPage && n.MergedAt.Before(boundary) {
					break
				}
				mr, skip, err := n.mergeRequest(skipLabel)
				if err != nil {
					yield(MergeRequest{}, err)
					return
				}
				if !skip && !yield(mr, nil) {
					return
				}
				count++
			}
			pending = slices.Delete(pending, 0, count)
			if !page.PageInfo.HasNextPage {
				return
			}
			cursor = page.PageInfo.EndCursor
		}
	}
}

func (gitHub) Description(url string) (string, error) {
	out, err := runCommand("gh", "pr", "view", url, "--json", "body")
	if err != nil {
		return "", err
	}
	var pull struct {
		Body string `json:"body"`
	}
	if err := json.Unmarshal(out, &pull); err != nil {
		return "", fmt.Errorf("gh: parse pull request: %w", err)
	}
	return pull.Body, nil
}

func (gitHub) CommitMergeRequests(sha string) ([]MergeRequest, error) {
	// gh fills in {owner}/{repo} from the repository in the current directory.
	out, err := runCommand("gh", "api", "repos/{owner}/{repo}/commits/"+sha+"/pulls")
	if err != nil {
		return nil, err
	}
	return parseGitHubPulls(out)
}

// parseGitHubPulls parses the REST list of pull requests of a commit.
func parseGitHubPulls(data []byte) ([]MergeRequest, error) {
	var pulls []struct {
		Number   int        `json:"number"`
		Title    string     `json:"title"`
		HTMLURL  string     `json:"html_url"`
		Draft    bool       `json:"draft"`
		MergedAt *time.Time `json:"merged_at"`
		User     struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if err := json.Unmarshal(data, &pulls); err != nil {
		return nil, fmt.Errorf("gh: parse pull requests: %w", err)
	}
	result := make([]MergeRequest, len(pulls))
	for i, p := range pulls {
		result[i] = MergeRequest{
			Number: p.Number,
			Ref:    "#" + strconv.Itoa(p.Number),
			Title:  p.Title,
			URL:    p.HTMLURL,
			Draft:  p.Draft,
			Author: Person{Username: p.User.Login},
		}
		if p.MergedAt != nil {
			result[i].MergedAt = *p.MergedAt
		}
	}
	return result, nil
}
