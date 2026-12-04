package engine

import (
	"sort"

	"shortcut-hinter/internal/model"
)

func (e *Engine) reservedIndex() map[string]model.ReservedCombo {
	idx := map[string]model.ReservedCombo{}
	for _, rc := range e.reserved {
		idx[ComboID(rc.Modifiers, rc.Key)] = rc
	}
	return idx
}

// scopeRank 作用域优先级：数字越小优先级越高。
func scopeRank(s model.Scope) int {
	switch s {
	case model.ScopeGlobal:
		return 0
	case model.ScopePage:
		return 1
	case model.ScopeDialog:
		return 2
	}
	return 9
}

// DetectConflicts 在当前生效绑定集合内识别 global/page/dialog 三级冲突。
// 同作用域内同组合键为同级别冲突；跨作用域同组合键为覆盖关系（高层级遮蔽低层级）。
func (e *Engine) DetectConflicts(active []scopedBinding, scope model.Scope, dialogID string) map[string][]model.Conflict {
	byCombo := map[string][]scopedBinding{}
	for _, sb := range active {
		id := ComboID(sb.Binding.Modifiers, sb.Binding.Key)
		byCombo[id] = append(byCombo[id], sb)
	}

	comboIDs := make([]string, 0, len(byCombo))
	for id := range byCombo {
		comboIDs = append(comboIDs, id)
	}
	sort.Strings(comboIDs)

	out := map[string][]model.Conflict{}
	for _, id := range comboIDs {
		group := byCombo[id]
		if len(group) < 2 {
			continue
		}
		for i := 0; i < len(group); i++ {
			for j := i + 1; j < len(group); j++ {
				a, b := group[i], group[j]
				level := a.Scope
				reasonKey := "conflict.sameScope"
				if a.Scope != b.Scope {
					if scopeRank(b.Scope) > scopeRank(a.Scope) {
						level = b.Scope
					}
					reasonKey = "conflict.override"
				}
				mods := NormalizeModifiers(a.Binding.Modifiers)
				combo := model.ComboRef{
					Modifiers: mods,
					Key:       a.Binding.Key,
					Display:   id,
				}
				c := model.Conflict{
					Level:    model.ConflictLevel(level),
					Scope:    string(scope),
					BindingA: a.Binding.ID,
					BindingB: b.Binding.ID,
					Combo:    combo,
					Reason:   reasonKey,
				}
				out[a.Binding.ID] = append(out[a.Binding.ID], c)
				out[b.Binding.ID] = append(out[b.Binding.ID], c)
			}
		}
	}
	return out
}

// SuggestAlternatives 为被浏览器/系统占用的组合键生成安全替代。
// 策略：先换修饰符组合，再换相邻物理键，避开保留键与现有绑定，最多返回 3 条。
func (e *Engine) SuggestAlternatives(ly *model.Layout, lang string, mods []string, key string,
	active []scopedBinding) []model.Alternative {

	taken := map[string]bool{}
	for _, sb := range active {
		taken[ComboID(sb.Binding.Modifiers, sb.Binding.Key)] = true
	}
	for id := range e.reservedIndex() {
		taken[id] = true
	}

	var out []model.Alternative
	seen := map[string]bool{}
	emit := func(candMods []string, candKey, noteKey string) bool {
		id := ComboID(candMods, candKey)
		if seen[id] || taken[id] {
			return false
		}
		seen[id] = true
		out = append(out, model.Alternative{
			Modifiers: NormalizeModifiers(candMods),
			Key:       candKey,
			Display:   e.DisplayCombo(ly, lang, candMods, candKey),
			NoteKey:   noteKey,
		})
		return len(out) >= 3
	}

	// 第一策略：替换修饰符组合，保持原键。
	for _, cand := range candidateModifiers(mods) {
		if emit(cand.mods, key, cand.noteKey) {
			return out
		}
	}
	// 第二策略：保留原修饰符，改用同排相邻物理键。
	for _, candKey := range neighborKeys(ly, key) {
		if emit(mods, candKey, "alt.physical") {
			return out
		}
	}
	return out
}

type candidate struct {
	mods    []string
	key     string
	noteKey string
}

// candidateModifiers 枚举更安全的修饰符替换：Ctrl -> Ctrl+Shift -> Alt -> Ctrl+Alt。
func candidateModifiers(base []string) []candidate {
	schemes := [][]string{
		{"Ctrl", "Shift"},
		{"Alt"},
		{"Ctrl", "Alt"},
		{"Alt", "Shift"},
		{"Ctrl", "Alt", "Shift"},
	}
	out := make([]candidate, 0, len(schemes))
	baseID := ComboID(base, "")
	for _, sc := range schemes {
		if ComboID(sc, "") == baseID {
			continue
		}
		out = append(out, candidate{mods: sc, noteKey: "alt.modifier"})
	}
	return out
}

// neighborKeys 选取同排物理位置相邻的备选键（近邻优先）。
func neighborKeys(ly *model.Layout, key string) []string {
	physical := physicalCode(ly, key)
	var center *model.PhysicalKey
	for i := range ly.Keys {
		if ly.Keys[i].Code == physical {
			center = &ly.Keys[i]
			break
		}
	}
	if center == nil {
		return nil
	}
	type neighbor struct {
		key  string
		dist int
	}
	var neighbors []neighbor
	for _, k := range ly.Keys {
		if k.Code == physical || k.Row != center.Row {
			continue
		}
		d := k.Col - center.Col
		if d < 0 {
			d = -d
		}
		if d <= 2 {
			neighbors = append(neighbors, neighbor{key: k.Code, dist: d})
		}
	}
	sort.Slice(neighbors, func(i, j int) bool {
		return neighbors[i].dist < neighbors[j].dist
	})
	out := make([]string, 0, len(neighbors))
	for _, n := range neighbors {
		out = append(out, n.key)
	}
	return out
}
