package gitinfo

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// RestoreRequest is the console's restore action. Compared must contain the
// commits the user has reviewed after the restore target.
type RestoreRequest struct {
	Target   string   `json:"target"`
	Compared []string `json:"compared"`
	Note     string   `json:"note"`
}

// RestoreResult describes the isolated restore worktree and marker commit.
type RestoreResult struct {
	Branch        string       `json:"branch"`
	WorktreePath  string       `json:"worktreePath"`
	TargetSHA     string       `json:"targetSha"`
	TargetShort   string       `json:"targetShort"`
	MarkerCommit  string       `json:"markerCommit"`
	Compared      []CommitInfo `json:"compared"`
	ChecklistPath string       `json:"checklistPath"`
	CreatedAt     string       `json:"createdAt"`
}

// GateError means the compare-before-restore gate was not satisfied.
type GateError struct {
	Reason  string       `json:"reason"`
	Missing []CommitInfo `json:"missing,omitempty"`
}

func (e *GateError) Error() string { return e.Reason }

// Restore enforces the workflow: every later commit on the two parallel
// change lines must have been compared against the baseline before the old
// version can be restored. The restore itself happens in an isolated linked
// worktree so the main working tree is never rewritten.
func (s *Service) Restore(req RestoreRequest) (*RestoreResult, error) {
	targetRef := strings.TrimSpace(req.Target)
	if targetRef == "" {
		targetRef = BaselineSHA
	}
	targetSHA, err := s.resolve(targetRef)
	if err != nil {
		return nil, fmt.Errorf("恢复目标无法解析: %w", err)
	}

	if len(req.Compared) == 0 {
		return nil, &GateError{Reason: "恢复旧版本前必须先比对 baseline 之后的后续提交"}
	}

	compared := make([]CommitInfo, 0, len(req.Compared))
	resolvedSHAs := map[string]bool{}
	for _, ref := range req.Compared {
		sha, err := s.resolve(ref)
		if err != nil {
			return nil, fmt.Errorf("待比对提交无法解析 %q: %w", ref, err)
		}
		if !s.isAncestor(targetSHA, sha) {
			return nil, &GateError{
				Reason: fmt.Sprintf("提交 %s 不是恢复目标 %s 之后的后续提交", sha[:min(12, len(sha))], targetSHA[:7]),
			}
		}
		info, err := s.commitInfo(sha, ref)
		if err != nil {
			return nil, err
		}
		compared = append(compared, info)
		resolvedSHAs[sha] = true
	}

	// Server-side enforcement of the two simultaneous change lines.
	missing := []CommitInfo{}
	for _, expected := range s.ExpectedComparedSHAs() {
		if !resolvedSHAs[expected.SHA] {
			missing = append(missing, expected)
		}
	}
	if len(missing) > 0 {
		return nil, &GateError{
			Reason:  "两处同时改动的后续提交尚未全部比对，恢复旧版本被拦截",
			Missing: missing,
		}
	}

	// Drop the stale registration left by the fixture's prunable worktree.
	_, _ = s.git("worktree", "prune")

	stamp := time.Now().UnixNano()
	dir := filepath.Join(s.root, ".restore-worktrees", fmt.Sprintf("restore-%d", stamp))
	branch := fmt.Sprintf("restore/negotiation-baseline-v1-%d", stamp)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return nil, err
	}
	if _, err := s.git("worktree", "add", "-b", branch, dir, targetSHA); err != nil {
		return nil, fmt.Errorf("创建隔离恢复工作树失败: %w", err)
	}

	checklist := s.renderChecklist(targetSHA, compared, req.Note)
	checklistPath := filepath.Join(dir, "RESTORE_CHECKLIST.md")
	if err := os.WriteFile(checklistPath, []byte(checklist), 0o644); err != nil {
		return nil, err
	}
	if _, err := s.gitIn(dir, "add", "RESTORE_CHECKLIST.md"); err != nil {
		return nil, err
	}
	subject := fmt.Sprintf("restore(negotiate): 恢复语言协商旧版本 %s", BaselineShort)
	body := s.renderCommitBody(targetSHA, compared)
	if _, err := s.gitIn(dir,
		"-c", "user.name="+SimulatorName,
		"-c", "user.email="+SimulatorEmail,
		"commit", "-m", subject, "-m", body,
	); err != nil {
		return nil, fmt.Errorf("写入恢复核查提交失败: %w", err)
	}
	markerOut, err := s.gitIn(dir, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	markerSHA := strings.TrimSpace(markerOut)

	return &RestoreResult{
		Branch:        branch,
		WorktreePath:  dir,
		TargetSHA:     targetSHA,
		TargetShort:   targetSHA[:7],
		MarkerCommit:  markerSHA,
		Compared:      compared,
		ChecklistPath: checklistPath,
		CreatedAt:     time.Now().Format(time.RFC3339),
	}, nil
}

func (s *Service) renderChecklist(target string, compared []CommitInfo, note string) string {
	var b strings.Builder
	b.WriteString("# 语言协商旧版本恢复核查清单\n\n")
	fmt.Fprintf(&b, "- 恢复目标：`%s`（negotiation-baseline-v1）\n", target)
	fmt.Fprintf(&b, "- 恢复时间：%s\n", time.Now().Format("2006-01-02 15:04:05 -07:00"))
	b.WriteString("- 恢复方式：隔离 Git 工作树 + 独立恢复分支，不改动主工作树\n\n")
	b.WriteString("## 先比对的后续提交\n\n")
	for _, c := range compared {
		fmt.Fprintf(&b, "- [x] `%s` %s — %s（作者 %s）\n", c.ShortSHA, c.Ref, c.Subject, c.Author)
	}
	if strings.TrimSpace(note) != "" {
		b.WriteString("\n## 备注\n\n" + strings.TrimSpace(note) + "\n")
	}
	b.WriteString("\n两项并行改动（地区变体链 A、权重规范化 B）均已逐项比对后才执行恢复。\n")
	return b.String()
}

func (s *Service) renderCommitBody(target string, compared []CommitInfo) string {
	var b strings.Builder
	fmt.Fprintf(&b, "按流程先比对 baseline 之后的 %d 个提交并逐项确认：\n\n", len(compared))
	for _, c := range compared {
		fmt.Fprintf(&b, "%s\n", c.SHA[:8])
	}
	fmt.Fprintf(&b, "\n恢复目标：negotiation-baseline-v1 (%s)\n", target)
	b.WriteString("由语言协商模拟器版本核查台创建于隔离工作树。")
	return b.String()
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
