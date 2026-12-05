package gitinfo

import (
	"sort"
	"strings"
)

// Overview builds the console snapshot. Missing scenario refs degrade to a
// partial overview with Available=false so callers can render the gap.
func (s *Service) Overview() Overview {
	ov := Overview{
		Root:             s.root,
		Changes:          []ChangeInfo{},
		Worktrees:        []WorktreeInfo{},
		ExpectedCompared: []string{RegionBranch, NormalizeBranch},
	}
	if _, err := s.git("rev-parse", "--git-dir"); err != nil {
		ov.Available = false
		ov.Message = "当前目录不是 Git 仓库，版本核查台仅展示引擎版本结果"
		return ov
	}
	ov.Available = true

	if head, err := s.commitInfo("HEAD", "HEAD"); err == nil {
		ov.Head = &head
	}
	baselineRef := BaselineSHA
	if _, err := s.resolve(BaselineSHA); err != nil {
		baselineRef = "main"
	}
	if base, err := s.commitInfo(baselineRef, "baseline"); err == nil {
		ov.Baseline = &base
	}

	ov.Changes = []ChangeInfo{
		s.changeInfo("A", "地区变体逐级回退链 ChainLeveled（并行改动 A）", RegionBranch),
		s.changeInfo("B", "无效权重规范化与重复语言合并（并行改动 B）", NormalizeBranch),
	}

	if restore, err := s.restoreInfo(); err == nil {
		ov.Restore = restore
	}
	ov.Worktrees = s.Worktrees()
	return ov
}

func (s *Service) changeInfo(id, title, branch string) ChangeInfo {
	ci := ChangeInfo{ID: id, Title: title, Branch: branch, Files: []FileChange{}}
	tipSHA, err := s.resolve(branch)
	if err != nil {
		ci.Available = false
		return ci
	}
	tip, err := s.commitInfo(tipSHA, branch)
	if err != nil {
		ci.Available = false
		return ci
	}
	ci.Tip = tip
	ci.Available = true
	baseSHA := BaselineSHA
	if _, err := s.resolve(BaselineSHA); err != nil {
		baseSHA = "main"
	}
	if base, err := s.commitInfo(baseSHA, "baseline"); err == nil {
		ci.Base = base
	}
	files, add, del, err := s.fileChanges(baseSHA, tipSHA)
	if err == nil {
		ci.Files = files
		ci.Insertions, ci.Deletions = add, del
	}
	return ci
}

func (s *Service) restoreInfo() (*RestoreInfo, error) {
	sha, err := s.resolve(LegacyRestoreBranch)
	if err != nil {
		return nil, err
	}
	commit, err := s.commitInfo(sha, LegacyRestoreBranch)
	if err != nil {
		return nil, err
	}
	ri := &RestoreInfo{
		Branch:    LegacyRestoreBranch,
		Commit:    commit,
		Target:    BaselineShort,
		Compared:  []string{"f2fa1b0", "359706d"},
		Available: true,
	}
	for _, wt := range s.Worktrees() {
		if wt.Branch == LegacyRestoreBranch {
			ri.WorktreePath = wt.Path
			ri.Prunable = wt.Prunable
		}
	}
	return ri, nil
}

// Worktrees parses `git worktree list --porcelain`.
func (s *Service) Worktrees() []WorktreeInfo {
	out, err := s.git("worktree", "list", "--porcelain")
	if err != nil {
		return []WorktreeInfo{}
	}
	wts := []WorktreeInfo{}
	var cur *WorktreeInfo
	flush := func() {
		if cur != nil {
			wts = append(wts, *cur)
			cur = nil
		}
	}
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			cur = &WorktreeInfo{Path: strings.TrimPrefix(line, "worktree ")}
		case strings.HasPrefix(line, "HEAD "):
			if cur != nil {
				cur.Head = strings.TrimPrefix(line, "HEAD ")
			}
		case strings.HasPrefix(line, "branch "):
			if cur != nil {
				cur.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
			}
		case line == "detached":
			if cur != nil {
				cur.Detached = true
			}
		case strings.HasPrefix(line, "prunable"):
			if cur != nil {
				cur.Prunable = true
			}
		}
	}
	flush()
	sort.SliceStable(wts, func(i, j int) bool { return wts[i].Path < wts[j].Path })
	return wts
}

// Compare returns the full diff between two refs for the review drawer.
func (s *Service) Compare(baseRef, headRef string) (*CompareReport, error) {
	baseSHA, err := s.resolve(baseRef)
	if err != nil {
		return nil, err
	}
	headSHA, err := s.resolve(headRef)
	if err != nil {
		return nil, err
	}
	base, err := s.commitInfo(baseSHA, baseRef)
	if err != nil {
		return nil, err
	}
	head, err := s.commitInfo(headSHA, headRef)
	if err != nil {
		return nil, err
	}
	files, add, del, err := s.fileChanges(baseSHA, headSHA)
	if err != nil {
		return nil, err
	}
	diff, err := s.git("diff", "--no-color", "--unified=3", baseSHA, headSHA)
	if err != nil {
		return nil, err
	}
	return &CompareReport{
		Base:       base,
		Head:       head,
		Files:      files,
		Diff:       diff,
		Insertions: add,
		Deletions:  del,
	}, nil
}

// ExpectedComparedSHAs resolves the two parallel change tips that must be
// reviewed before restoring the baseline.
func (s *Service) ExpectedComparedSHAs() []CommitInfo {
	out := make([]CommitInfo, 0, 2)
	for _, branch := range []string{RegionBranch, NormalizeBranch} {
		if info, err := s.commitInfo(branch, branch); err == nil {
			out = append(out, info)
		}
	}
	return out
}
