// Package gitinfo reads the local language-negotiation scenario repository and
// powers the version-verification console: it describes the v1 baseline, the
// two parallel change commits, their diffs and the compare-before-restore gate.
package gitinfo

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Scenario refs seeded with the task workspace.
const (
	BaselineSHA         = "3d9d4629a9fa448cc33d466920505de0e8cdee06"
	BaselineShort       = "3d9d462"
	RegionBranch        = "change/region-variant"
	NormalizeBranch     = "change/weight-normalize"
	LegacyRestoreBranch = "restore/negotiation-negotiation-baseline-v1-1796421071663162376"
	SimulatorName       = "Language Negotiation Simulator"
	SimulatorEmail      = "simulator@local"
)

var safeRefRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/\-]{0,120}$`)

// CommitInfo is a compact commit descriptor shown in the console.
type CommitInfo struct {
	SHA      string `json:"sha"`
	ShortSHA string `json:"shortSha"`
	Subject  string `json:"subject"`
	Author   string `json:"author"`
	Date     string `json:"date"`
	Ref      string `json:"ref,omitempty"`
}

// FileChange is one file in a commit comparison.
type FileChange struct {
	Status  string `json:"status"`
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

// ChangeInfo describes one of the two simultaneous negotiation changes.
type ChangeInfo struct {
	ID         string       `json:"id"`
	Title      string       `json:"title"`
	Branch     string       `json:"branch"`
	Tip        CommitInfo   `json:"tip"`
	Base       CommitInfo   `json:"base"`
	Files      []FileChange `json:"files"`
	Insertions int          `json:"insertions"`
	Deletions  int          `json:"deletions"`
	Available  bool         `json:"available"`
}

// RestoreInfo describes the existing baseline-restore ref/worktree.
type RestoreInfo struct {
	Branch       string     `json:"branch"`
	Commit       CommitInfo `json:"commit"`
	Target       string     `json:"target"`
	Compared     []string   `json:"compared"`
	WorktreePath string     `json:"worktreePath,omitempty"`
	Prunable     bool       `json:"prunable"`
	Available    bool       `json:"available"`
}

// WorktreeInfo is one linked worktree registration.
type WorktreeInfo struct {
	Path     string `json:"path"`
	Head     string `json:"head"`
	Branch   string `json:"branch,omitempty"`
	Detached bool   `json:"detached"`
	Prunable bool   `json:"prunable"`
}

// Overview is the full console snapshot.
type Overview struct {
	Available        bool           `json:"available"`
	Root             string         `json:"root"`
	Head             *CommitInfo    `json:"head,omitempty"`
	Baseline         *CommitInfo    `json:"baseline,omitempty"`
	Changes          []ChangeInfo   `json:"changes"`
	Restore          *RestoreInfo   `json:"restore,omitempty"`
	Worktrees        []WorktreeInfo `json:"worktrees"`
	ExpectedCompared []string       `json:"expectedCompared"`
	Message          string         `json:"message,omitempty"`
}

// CompareReport is a base..head diff for the review drawer.
type CompareReport struct {
	Base       CommitInfo   `json:"base"`
	Head       CommitInfo   `json:"head"`
	Files      []FileChange `json:"files"`
	Diff       string       `json:"diff"`
	Insertions int          `json:"insertions"`
	Deletions  int          `json:"deletions"`
}

// Service runs git commands against the scenario repository.
type Service struct {
	root    string
	timeout time.Duration
}

// New discovers the repository root from REPO_ROOT or the current directory.
func New() (*Service, error) {
	root := os.Getenv("REPO_ROOT")
	if root == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		root = cwd
	}
	if resolved, err := findRepoRoot(root); err == nil {
		root = resolved
	}
	return &Service{root: root, timeout: 20 * time.Second}, nil
}

// NewWithRoot builds a service for an explicit repository root (tests).
func NewWithRoot(root string) *Service {
	return &Service{root: root, timeout: 20 * time.Second}
}

// Root returns the repository root.
func (s *Service) Root() string { return s.root }

func findRepoRoot(start string) (string, error) {
	dir := start
	for {
		if info, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			if info.IsDir() || info.Mode().IsRegular() {
				return dir, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no .git found from %s", start)
		}
		dir = parent
	}
}

func (s *Service) git(args ...string) (string, error) {
	return s.gitIn(s.root, args...)
}

func (s *Service) gitIn(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return string(out), fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(exitErr.Stderr)))
		}
		return string(out), fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}

// ValidateRef rejects option-like or malformed refs before they reach git.
func ValidateRef(ref string) error {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "-") || strings.Contains(ref, "..") {
		return fmt.Errorf("invalid git ref %q", ref)
	}
	if !safeRefRE.MatchString(ref) {
		return fmt.Errorf("invalid git ref %q", ref)
	}
	return nil
}

func (s *Service) resolve(ref string) (string, error) {
	if err := ValidateRef(ref); err != nil {
		return "", err
	}
	out, err := s.git("rev-parse", "--verify", "--quiet", ref)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func (s *Service) isAncestor(base, head string) bool {
	if _, err := s.git("merge-base", "--is-ancestor", base, head); err != nil {
		return false
	}
	return true
}

func (s *Service) commitInfo(ref, label string) (CommitInfo, error) {
	if _, err := s.resolve(ref); err != nil {
		return CommitInfo{}, err
	}
	out, err := s.git("log", "-1", "--format=%H\x1f%h\x1f%an\x1f%ad\x1f%s", "--date=iso", ref)
	if err != nil {
		return CommitInfo{}, err
	}
	fields := strings.Split(strings.TrimRight(out, "\n"), "\x1f")
	if len(fields) < 5 {
		return CommitInfo{}, fmt.Errorf("unexpected git log output for %s: %q", ref, out)
	}
	return CommitInfo{
		SHA:      strings.TrimSpace(fields[0]),
		ShortSHA: strings.TrimSpace(fields[1]),
		Author:   strings.TrimSpace(fields[2]),
		Date:     strings.TrimSpace(fields[3]),
		Subject:  strings.TrimSpace(fields[4]),
		Ref:      label,
	}, nil
}

func (s *Service) fileChanges(base, head string) ([]FileChange, int, int, error) {
	numstat, err := s.git("diff", "--numstat", base, head)
	if err != nil {
		return nil, 0, 0, err
	}
	statusOut, err := s.git("diff", "--name-status", base, head)
	if err != nil {
		return nil, 0, 0, err
	}
	statusByPath := map[string]string{}
	for _, line := range strings.Split(strings.TrimRight(statusOut, "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		path := fields[len(fields)-1]
		status := fields[0]
		if len(status) > 1 {
			status = string(status[0])
		}
		statusByPath[path] = status
	}
	changes := make([]FileChange, 0)
	addTotal, delTotal := 0, 0
	for _, line := range strings.Split(strings.TrimRight(numstat, "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 3 {
			continue
		}
		added, removed := atoiSafe(fields[0]), atoiSafe(fields[1])
		path := fields[len(fields)-1]
		addTotal += added
		delTotal += removed
		changes = append(changes, FileChange{
			Status:  statusByPath[path],
			Path:    path,
			Added:   added,
			Removed: removed,
		})
	}
	return changes, addTotal, delTotal, nil
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}
