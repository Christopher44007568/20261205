package migration

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	localePattern   = regexp.MustCompile(`^[a-zA-Z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
	regionPattern   = regexp.MustCompile(`^[A-Z]{2}$`)
	resourcePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*\.[A-Za-z0-9]+$`)
)

func overrideKey(kind, id string) string { return kind + "/" + id }

func validateTarget(item Item, target string) string {
	if target == "" {
		return "尚未指定新代码"
	}
	if target == item.Old {
		return "新代码不能与旧代码相同"
	}
	switch item.Kind {
	case KindLocale:
		if !localePattern.MatchString(target) {
			return "locale 需符合 BCP 47 形式，例如 sr-Latn-RS"
		}
	case KindRegion:
		if !regionPattern.MatchString(target) {
			return "地区别名必须是两位大写 ISO 3166 代码，例如 RS"
		}
	case KindResource:
		if strings.ContainsAny(target, `/\`) {
			return "资源文件名不能包含目录分隔符"
		}
		if !resourcePattern.MatchString(target) {
			return "资源文件名需保留扩展名，例如 bundle_sr-Latn-RS.po"
		}
	case KindPreference:
		if strings.ContainsAny(target, " \t\r\n") {
			return "偏好值不能包含空白字符"
		}
	}
	return ""
}

func findItem(categories []Category, kind, id string) *Item {
	for ci := range categories {
		if categories[ci].Kind != kind {
			continue
		}
		for ii := range categories[ci].Items {
			if categories[ci].Items[ii].ID == id {
				return &categories[ci].Items[ii]
			}
		}
	}
	return nil
}

func resourceCollision(categories []Category, item Item, target string) bool {
	if item.Kind != KindResource {
		return false
	}
	for _, cat := range categories {
		for _, other := range cat.Items {
			if other.Kind != KindResource || other.ID == item.ID {
				continue
			}
			if other.Old == target || other.Target == target {
				return true
			}
		}
	}
	return false
}

// BuildPlan resolves automatic mappings plus operator overrides on a clone of
// the current snapshot. The original snapshot is never touched.
func BuildPlan(snapshot Snapshot, overrides []Override) Plan {
	categories := cloneCategories(snapshot.Categories)
	issues := make([]PlanIssue, 0)
	byKey := map[string]Override{}
	for _, raw := range overrides {
		o := normalizeOverride(raw)
		if o.Kind == "" || o.ID == "" {
			continue
		}
		byKey[overrideKey(o.Kind, o.ID)] = o
	}

	// Pass 1: apply overrides and mark which items have a target. Separating
	// resolution from validation makes duplicate-target detection independent
	// of item order.
	for ci := range categories {
		for ii := range categories[ci].Items {
			item := &categories[ci].Items[ii]
			item.Issue = ""
			if o, ok := byKey[overrideKey(item.Kind, item.ID)]; ok {
				item.Target = o.New
				item.Auto = false
				if o.New != "" {
					item.Reason = ""
				}
			}
			item.Resolved = item.Target != ""
		}
	}

	// Pass 2: validate every target now that all proposals are visible.
	for ci := range categories {
		for ii := range categories[ci].Items {
			item := &categories[ci].Items[ii]
			if !item.Resolved {
				continue
			}
			if msg := validateTarget(*item, item.Target); msg != "" {
				item.Issue = msg
				issues = append(issues, PlanIssue{Kind: item.Kind, ID: item.ID, Message: msg})
				continue
			}
			if resourceCollision(categories, *item, item.Target) {
				msg := fmt.Sprintf("目标文件名 %s 与现有资源或另一个目标冲突", item.Target)
				item.Issue = msg
				issues = append(issues, PlanIssue{Kind: item.Kind, ID: item.ID, Message: msg})
			}
		}
	}

	unresolved := make([]Item, 0)
	for _, cat := range categories {
		for _, item := range cat.Items {
			if !item.Resolved {
				unresolved = append(unresolved, item)
			}
		}
	}

	return Plan{
		Revision:   snapshot.Revision,
		Phase:      snapshot.Phase,
		Categories: categories,
		Counts:     countItems(categories),
		Unresolved: unresolved,
		Issues:     issues,
		Ready:      len(unresolved) == 0 && len(issues) == 0,
	}
}

func cloneCategories(categories []Category) []Category {
	out := make([]Category, len(categories))
	for i, cat := range categories {
		out[i] = Category{
			Kind:        cat.Kind,
			Title:       cat.Title,
			Description: cat.Description,
			Items:       cloneItems(cat.Items),
		}
	}
	return out
}

func cloneSnapshot(s Snapshot) Snapshot {
	s.Categories = cloneCategories(s.Categories)
	return s
}

func countByKind(categories []Category, kind string) int {
	for _, cat := range categories {
		if cat.Kind == kind {
			return len(cat.Items)
		}
	}
	return 0
}
