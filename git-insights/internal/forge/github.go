package forge

import (
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"strconv"
	"time"
)

// gitHub implements Forge with the gh CLI. Only CommitMergeRequests is
// supported so far.
type gitHub struct{}

var errGitHubNotSupported = errors.New("not supported on GitHub yet")

func (gitHub) Project() (string, error) { return "", errGitHubNotSupported }

func (gitHub) OpenMergeRequests() ([]MergeRequest, error) { return nil, errGitHubNotSupported }

func (gitHub) MergedMergeRequests(string) iter.Seq2[MergeRequest, error] {
	return func(yield func(MergeRequest, error) bool) {
		yield(MergeRequest{}, errGitHubNotSupported)
	}
}

func (gitHub) Description(string) (string, error) { return "", errGitHubNotSupported }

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
