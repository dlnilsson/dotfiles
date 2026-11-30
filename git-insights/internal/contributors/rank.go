// Package contributors ranks Git authors by lines added and deleted.
package contributors

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"math"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Progress measures completed commits against the history selected for the scan.
type Progress struct {
	Scanned int
	Total   int
}

func (p Progress) Fraction() float64 {
	if p.Total == 0 {
		return 0
	}
	return float64(p.Scanned) / float64(p.Total)
}

func (p Progress) String() string {
	if p.Total == 0 {
		return "Counting commits…"
	}
	return fmt.Sprintf("%d/%d commits scanned", p.Scanned, p.Total)
}

// Contribution holds the text changes attributed to a single Git author.
type Contribution struct {
	Author     string
	Insertions int
	Deletions  int
}

func (c Contribution) Total() int { return c.Insertions + c.Deletions }

// Rank counts text changes reachable from HEAD, optionally restricted to paths.
func Rank(ctx context.Context, notify func(Progress), paths ...string) ([]Contribution, error) {
	revision := "HEAD"
	var status Progress
	var onCommit func(int)
	if notify != nil {
		notify(status)
		// Count and scan the same revision even if HEAD moves during the scan.
		head, err := gitOutput(ctx, "rev-parse", "--verify", "HEAD")
		if err != nil {
			return nil, err
		}
		revision = head
		count, err := gitOutput(ctx, append([]string{"rev-list", "--count", revision, "--"}, paths...)...)
		if err != nil {
			return nil, err
		}
		status.Total, err = strconv.Atoi(count)
		if err != nil {
			return nil, fmt.Errorf("invalid git rev-list count %q: %w", count, err)
		}
		notify(status)
		lastUpdate := time.Now()
		onCommit = func(completed int) {
			status.Scanned = completed
			if time.Since(lastUpdate) >= 100*time.Millisecond {
				notify(status)
				lastUpdate = time.Now()
			}
		}
	}
	args := []string{"log", "--format=@%aN <%aE>", "--numstat", "-M", "-C", "-C",
		"--no-textconv", "--no-relative", "--no-color", "--no-notes", "--no-show-signature", "--diff-merges=off", revision, "--"}
	cmd := exec.CommandContext(ctx, "git", append(args, paths...)...)
	if notify != nil {
		cmd.Env = append(cmd.Environ(), "GIT_FLUSH=1")
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	counts, readErr := readCounts(stdout, onCommit)
	stdout.Close()
	err = cmd.Wait()
	if readErr != nil {
		return nil, readErr
	}
	if err != nil {
		return nil, fmt.Errorf("git log: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if notify != nil {
		notify(status)
	}
	ranks := make([]Contribution, 0, len(counts))
	for _, author := range counts {
		ranks = append(ranks, *author)
	}
	slices.SortFunc(ranks, func(a, b Contribution) int {
		return cmp.Or(cmp.Compare(b.Total(), a.Total()), strings.Compare(a.Author, b.Author))
	})
	return ranks, nil
}

func gitOutput(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(exit.Stderr)))
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func readCounts(r io.Reader, onCommit func(completed int)) (map[string]*Contribution, error) {
	var author *Contribution
	var commits int
	counts := make(map[string]*Contribution)
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), math.MaxInt)
	for scanner.Scan() {
		line := scanner.Text()
		if name, ok := strings.CutPrefix(line, "@"); ok {
			if onCommit != nil {
				onCommit(commits) // The next author header ends the previous diff.
			}
			commits++
			name = strings.ToValidUTF8(name, "�")
			author = counts[name]
			if author == nil {
				author = &Contribution{Author: name}
				counts[name] = author
			}
			continue
		}
		added, rest, ok := strings.Cut(line, "\t")
		if !ok || added == "-" {
			continue
		}
		deleted, _, _ := strings.Cut(rest, "\t")
		a, errAdd := strconv.Atoi(added)
		d, errDelete := strconv.Atoi(deleted)
		if errAdd != nil || errDelete != nil {
			return nil, fmt.Errorf("unexpected git numstat counts %q and %q", added, deleted)
		}
		if author == nil {
			return nil, fmt.Errorf("git numstat before author header")
		}
		author.Insertions += a
		author.Deletions += d
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if onCommit != nil {
		onCommit(commits)
	}
	return counts, nil
}
