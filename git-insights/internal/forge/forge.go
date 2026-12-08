// Package forge abstracts code hosting services (GitLab and GitHub) that
// serve merge requests for the repository in the current directory.
package forge

import (
	"errors"
	"fmt"
	"iter"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

// Person is the author or a reviewer of a merge request.
type Person struct {
	Name     string
	Username string
	Emails   []string
}

// MergeRequest is an open merge request (GitLab) or pull request (GitHub).
type MergeRequest struct {
	Number    int       // GitLab iid or GitHub number
	Ref       string    // display reference: "!123" on GitLab, "#123" on GitHub
	MergedAt  time.Time // zero unless merged
	Title     string
	URL       string
	Draft     bool
	Approved  bool     // approved by someone other than the author
	Approvers []string // usernames, the author included if they self-approved
	Author    Person
	Reviewers []Person
}

// Forge is a code hosting service that serves merge requests for the
// current repository.
type Forge interface {
	// Project returns the repository name on the forge, e.g. "group/repo".
	Project() (string, error)
	OpenMergeRequests() ([]MergeRequest, error)
	// MergedMergeRequests yields merge requests, most recently merged first,
	// leaving out those labeled skipLabel (none when empty). It fetches more
	// pages until the caller stops or none are left; on failure it yields an error.
	MergedMergeRequests(skipLabel string) iter.Seq2[MergeRequest, error]
	// Description returns the markdown description of the merge request at url.
	Description(url string) (string, error)
	// CommitMergeRequests returns the merge requests that contain commit sha.
	CommitMergeRequests(sha string) ([]MergeRequest, error)
}

// Detect picks the forge from the host of the origin remote of the
// repository in the current directory.
func Detect() (Forge, error) {
	if _, err := runCommand("git", "rev-parse", "--git-dir"); err != nil {
		return nil, errors.New("not a git repository")
	}
	output, err := runCommand("git", "remote", "get-url", "origin")
	if err != nil {
		return nil, err
	}
	host := remoteHost(strings.TrimSpace(string(output)))
	if host == "github.com" || sshHostname(host) == "github.com" {
		return gitHub{}, nil
	}
	// Any other host is treated as GitLab, so self-hosted instances work.
	return gitLab{}, nil
}

// remoteHost returns the host of a git remote URL, either URL form
// (https://host/path, ssh://git@host:22/path) or scp-like form (git@host:path).
func remoteHost(remote string) string {
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil {
			return ""
		}
		return u.Hostname()
	}
	host, _, _ := strings.Cut(remote, ":")
	if _, after, ok := strings.Cut(host, "@"); ok {
		host = after
	}
	return host
}

// sshHostname resolves an ~/.ssh/config Host alias (e.g. "github-work") to
// its HostName, or returns "" when ssh cannot resolve it.
func sshHostname(alias string) string {
	out, err := runCommand("ssh", "-G", alias)
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(out)) {
		if v, ok := strings.CutPrefix(line, "hostname "); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// runCommand executes a command and returns stdout.
func runCommand(name string, args ...string) ([]byte, error) {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			return nil, fmt.Errorf("%s: %w\n%s", name, err, exitErr.Stderr)
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}
