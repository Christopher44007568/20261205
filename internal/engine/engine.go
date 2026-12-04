package engine

import (
	"fmt"
	"sort"
	"strings"

	"shortcut-hinter/internal/model"
)

// modifierOrder 定义组合键修饰符的规范顺序，保证同键不同写法可对账。
var modifierOrder = map[string]int{
	"Ctrl": 0, "Control": 0,
	"Alt":   1,
	"Shift": 2,
	"Meta":  3, "Cmd": 3, "Win": 3, "Command": 3,
}

// canonicalModifier 归一化修饰符命名。
func canonicalModifier(m string) string {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "ctrl", "control":
		return "Ctrl"
	case "alt", "option":
		return "Alt"
	case "shift":
		return "Shift"
	case "meta", "cmd", "win", "command":
		return "Meta"
	}
	return m
}

// NormalizeModifiers 去重并按规范顺序返回修饰符。
func NormalizeModifiers(mods []string) []string {
	seen := map[string]bool{}
	for _, m := range mods {
		seen[canonicalModifier(m)] = true
	}
	out := make([]string, 0, len(seen))
	for m := range seen {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		return modifierOrder[out[i]] < modifierOrder[out[j]]
	})
	return out
}

// ComboID 返回组合键的稳定标识，用于冲突比对。
func ComboID(mods []string, key string) string {
	return strings.Join(NormalizeModifiers(mods), "+") + "+" + key
}

// Engine 持有本地布局、键位映射、保留键与文案字典。
type Engine struct {
	layouts  map[string]*model.Layout
	keymap   *model.Keymap
	reserved []model.ReservedCombo
	messages map[string]map[string]string // language -> key -> text
	hints    map[string]map[string]string // bindingID -> language -> override
}

func New(layouts []model.Layout, keymap *model.Keymap, reserved []model.ReservedCombo,
	messages map[string]map[string]string, hints map[string]map[string]string) *Engine {
	e := &Engine{
		layouts:  map[string]*model.Layout{},
		keymap:   keymap,
		reserved: reserved,
		messages: messages,
		hints:    hints,
	}
	for i := range layouts {
		ly := layouts[i]
		e.layouts[ly.ID] = &ly
	}
	return e
}

// Layout 返回布局副本的指针视图（只读使用）。
func (e *Engine) Layout(id string) (*model.Layout, error) {
	if ly, ok := e.layouts[id]; ok {
		return ly, nil
	}
	return nil, fmt.Errorf("layout %q not found", id)
}

func (e *Engine) Layouts() []string {
	ids := make([]string, 0, len(e.layouts))
	for id := range e.layouts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// physicalCode 把逻辑码解析为当前布局下的物理码。
func physicalCode(ly *model.Layout, logicalKey string) string {
	if ly.LogicalToPhysical != nil {
		if pc, ok := ly.LogicalToPhysical[logicalKey]; ok {
			return pc
		}
	}
	return logicalKey
}

// keyLabel 取物理码在当前修饰状态下的键帽文案。
func keyLabel(ly *model.Layout, physical, displayKey string, mods []string) string {
	hasShift := false
	hasAlt := false
	for _, m := range mods {
		switch m {
		case "Shift":
			hasShift = true
		case "Alt":
			hasAlt = true
		}
	}
	if hasAlt && ly.AltLabels != nil {
		if label, ok := ly.AltLabels[physical]; ok && label != "" {
			return label
		}
	}
	if hasShift && ly.ShiftLabels != nil {
		if label, ok := ly.ShiftLabels[physical]; ok && label != "" {
			return label
		}
	}
	if label, ok := ly.Labels[physical]; ok && label != "" {
		return label
	}
	return displayKey
}

// DisplayCombo 生成布局相关的组合键展示文案，例如 Ctrl+S / Strg+S。
func (e *Engine) DisplayCombo(ly *model.Layout, lang string, mods []string, logicalKey string) string {
	physical := physicalCode(ly, logicalKey)
	label := keyLabel(ly, physical, logicalKey, mods)
	parts := make([]string, 0, len(mods)+1)
	for _, m := range mods {
		parts = append(parts, e.modifierName(lang, m))
	}
	parts = append(parts, label)
	return strings.Join(parts, "+")
}

func (e *Engine) modifierName(lang, modifier string) string {
	key := "mod." + strings.ToLower(modifier)
	if text, ok := e.messages[lang][key]; ok {
		return text
	}
	if text, ok := e.messages["zh-CN"][key]; ok {
		return text
	}
	return modifier
}

func (e *Engine) msg(lang, key string) string {
	if dict, ok := e.messages[lang]; ok {
		if text, ok := dict[key]; ok {
			return text
		}
	}
	if text, ok := e.messages["zh-CN"][key]; ok {
		return text
	}
	return key
}

// physicalPos 返回物理键的行列位置。
func physicalPos(ly *model.Layout, physical string) [2]int {
	for _, k := range ly.Keys {
		if k.Code == physical {
			return [2]int{k.Row, k.Col}
		}
	}
	return [2]int{-1, -1}
}
