package gitinfo

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test Builder", "GIT_AUTHOR_EMAIL=test@local",
		"GIT_COMMITTER_NAME=Test Builder", "GIT_COMMITTER_EMAIL=test@local")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s in %s failed: %v\n%s", strings.Join(args, " "), dir, err, out)
	}
	return string(out)
}

func TestOverviewAgainstScenarioRepo(t *testing.T) {
	svc, err := New()
	if err != nil {
		t.Skipf("no repo root: %v", err)
	}
	if _, err := svc.resolve(BaselineSHA); err != nil {
		t.Skip("scenario baseline commit not present in this checkout")
	}
	ov := svc.Overview()
	if !ov.Available {
		t.Fatalf("expected available overview: %s", ov.Message)
	}
	if ov.Baseline == nil || ov.Baseline.SHA != BaselineSHA {
		t.Fatalf("baseline wrong: %+v", ov.Baseline)
	}
	if len(ov.Changes) != 2 {
		t.Fatalf("want 2 parallel changes, got %d", len(ov.Changes))
	}
	for _, ch := range ov.Changes {
		if !ch.Available || ch.Tip.SHA == "" || len(ch.Files) == 0 {
			t.Fatalf("change %s incomplete: %+v", ch.ID, ch)
		}
	}
	cmp, err := svc.Compare(BaselineShort, RegionBranch)
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if !strings.Contains(cmp.Diff, "ChainLeveled") {
		t.Fatal("region compare diff should mention ChainLeveled")
	}
}

func TestRestoreGateRequiresBothComparedCommits(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-b", "main")
	gitIn(t, repo, "config", "user.name", "Test Builder")
	gitIn(t, repo, "config", "user.email", "test@local")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("baseline\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "add", "README.md")
	gitIn(t, repo, "commit", "-m", "baseline v1")
	baseline := strings.TrimSpace(gitIn(t, repo, "rev-parse", "HEAD"))

	makeBranchCommit := func(branch, file, content, subject string) string {
		gitIn(t, repo, "branch", "-f", branch, baseline)
		gitIn(t, repo, "checkout", branch)
		if err := os.WriteFile(filepath.Join(repo, file), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		gitIn(t, repo, "add", file)
		gitIn(t, repo, "commit", "-m", subject)
		sha := strings.TrimSpace(gitIn(t, repo, "rev-parse", "HEAD"))
		gitIn(t, repo, "checkout", "main")
		return sha
	}
	shaA := makeBranchCommit(RegionBranch, "region.go", "package x\n", "change A region chain")
	shaB := makeBranchCommit(NormalizeBranch, "normalize.go", "package x\n", "change B normalize")

	svc := NewWithRoot(repo)

	if _, err := svc.Restore(RestoreRequest{Target: baseline, Compared: []string{shaA}}); err == nil {
		t.Fatal("restore with only one compared commit must be blocked")
	} else {
		var gate *GateError
		if !asGateError(err, &gate) || len(gate.Missing) != 1 {
			t.Fatalf("want gate error with 1 missing, got %v", err)
		}
	}

	res, err := svc.Restore(RestoreRequest{
		Target:   baseline,
		Compared: []string{shaA, shaB},
		Note:     "test restore",
	})
	if err != nil {
		t.Fatalf("gated restore should succeed: %v", err)
	}
	if _, err := os.Stat(res.WorktreePath); err != nil {
		t.Fatalf("worktree dir missing: %v", err)
	}
	head := strings.TrimSpace(gitIn(t, res.WorktreePath, "rev-parse", "HEAD"))
	if head != res.MarkerCommit {
		t.Fatalf("marker commit mismatch: %s vs %s", head, res.MarkerCommit)
	}
	subject := gitIn(t, res.WorktreePath, "log", "-1", "--format=%s")
	if !strings.Contains(subject, "恢复语言协商旧版本") {
		t.Fatalf("marker subject wrong: %q", subject)
	}
	if _, err := os.Stat(res.ChecklistPath); err != nil {
		t.Fatalf("checklist missing: %v", err)
	}
}

func asGateError(err error, target **GateError) bool {
	for err != nil {
		if g, ok := err.(*GateError); ok {
			*target = g
			return true
		}
		type unwrapper interface{ Unwrap() error }
		u, ok := err.(unwrapper)
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}
