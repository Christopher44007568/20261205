package engine

import (
	"sort"

	"shortcut-hinter/internal/model"
)

// scopedBinding 把绑定与其所属作用域绑定在一起，便于冲突检测。
type scopedBinding struct {
	Binding model.Binding
	Scope   model.Scope
}

// CollectScopes 按请求作用域收集生效绑定：
// global 始终生效；page 在页面/弹窗作用域生效；dialog 仅弹窗作用域且 DialogID 匹配。
func (e *Engine) CollectScopes(scope model.Scope, dialogID string) []scopedBinding {
	var out []scopedBinding
	add := func(list model.BindingList, s model.Scope) {
		for _, b := range list {
			out = append(out, scopedBinding{Binding: b, Scope: s})
		}
	}
	add(e.keymap.Bindings[string(model.ScopeGlobal)], model.ScopeGlobal)

	switch scope {
	case model.ScopePage:
		add(e.keymap.Bindings[string(model.ScopePage)], model.ScopePage)
	case model.ScopeDialog:
		add(e.keymap.Bindings[string(model.ScopePage)], model.ScopePage)
		dialogs := e.keymap.Bindings["dialog:"+dialogID]
		add(dialogs, model.ScopeDialog)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Scope != out[j].Scope {
			return out[i].Scope < out[j].Scope
		}
		return out[i].Binding.ID < out[j].Binding.ID
	})
	return out
}

// imeEffect 判定输入法激活时组合键的去向。
// 不含 Ctrl/Meta 的字母键会被输入法吞掉；含 Ctrl/Meta 的组合通常透传。
func imeEffect(b model.Binding, imeActive bool) string {
	if !imeActive {
		return "none"
	}
	hasCommandModifier := false
	for _, m := range b.Modifiers {
		if m == "Ctrl" || m == "Meta" {
			hasCommandModifier = true
		}
	}
	if !hasCommandModifier {
		return "swallowed"
	}
	return "passthrough"
}

// hintText 解析多语言提示文案：本地覆盖优先，其次绑定描述，最后字典兜底。
func (e *Engine) hintText(b model.Binding, lang string) string {
	if dict, ok := e.hints[b.ID]; ok {
		if text, ok := dict[lang]; ok && text != "" {
			return text
		}
	}
	if b.HintOverrides != nil {
		if text, ok := b.HintOverrides[lang]; ok && text != "" {
			return text
		}
	}
	if b.Description != "" {
		return b.Description
	}
	return e.msg(lang, "hint."+b.Action)
}

// Resolve 依据布局、语言、输入法与作用域解析全部提示，并附带冲突与替代建议。
func (e *Engine) Resolve(req model.ResolveRequest) ([]model.Hint, error) {
	ly, err := e.Layout(req.LayoutID)
	if err != nil {
		return nil, err
	}
	active := e.CollectScopes(req.Scope, req.DialogID)
	conflicts := e.DetectConflicts(active, req.Scope, req.DialogID)
	reservedSet := e.reservedIndex()

	hints := make([]model.Hint, 0, len(active))
	for _, sb := range active {
		b := sb.Binding
		mods := NormalizeModifiers(b.Modifiers)
		physical := physicalCode(ly, b.Key)
		combo := model.ComboRef{
			Modifiers:    mods,
			Key:          b.Key,
			Display:      e.DisplayCombo(ly, req.Language, mods, b.Key),
			PhysicalCode: physical,
			PhysicalPos:  physicalPos(ly, physical),
		}
		hint := model.Hint{
			BindingID: b.ID,
			Action:    b.Action,
			Scope:     sb.Scope,
			Combo:     combo,
			HintText:  e.hintText(b, req.Language),
			IMEEffect: imeEffect(b, req.IMEActive),
			Editable:  true,
		}
		if list, ok := conflicts[b.ID]; ok {
			resolved := make([]model.Conflict, len(list))
			for i, c := range list {
				c.Reason = e.msg(req.Language, c.Reason)
				c.Combo.Display = e.DisplayCombo(ly, req.Language, c.Combo.Modifiers, c.Combo.Key)
				c.Combo.PhysicalCode = physical
				c.Combo.PhysicalPos = physicalPos(ly, physical)
				resolved[i] = c
			}
			hint.Conflicts = resolved
		}
		id := ComboID(mods, b.Key)
		if rc, ok := reservedSet[id]; ok {
			hint.Conflicts = append(hint.Conflicts, model.Conflict{
				Level:    model.LevelReserved,
				Scope:    string(req.Scope),
				BindingA: b.ID,
				Combo:    combo,
				Reason:   e.msg(req.Language, rc.ReasonKey),
			})
			hint.Alternatives = e.SuggestAlternatives(ly, req.Language, mods, b.Key, active)
		}
		hints = append(hints, hint)
	}
	return hints, nil
}

// OverrideHintText 仅修改本地提示文案，绝不改动实际快捷键绑定。
func (e *Engine) OverrideHintText(bindingID, lang, text string) error {
	if e.hints == nil {
		e.hints = map[string]map[string]string{}
	}
	if _, ok := e.hints[bindingID]; !ok {
		e.hints[bindingID] = map[string]string{}
	}
	e.hints[bindingID][lang] = text
	return nil
}

// HintOverrides 导出版本化文案覆盖，供本地持久化。
func (e *Engine) HintOverrides() map[string]map[string]string {
	return e.hints
}
