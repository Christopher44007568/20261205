package main

import (
	"fmt"
	"net/mail"
	"strconv"
	"strings"
)

// runValidation derives boundary issues purely from the request payload.
// Issue IDs are stable (severity + section + field + rule) so the client can
// keep positions of unresolved issues consistent across re-validation.
func runValidation(object string, values, ignores map[string]string) []Issue {
	var issues []Issue
	add := func(sev, section, field, label, rule, msg, sug, fix string) {
		id := sev + ":" + section + "." + field + ":" + rule
		if _, ignored := ignores[id]; ignored {
			return // ignored warnings stay out of the active list
		}
		issues = append(issues, Issue{
			ID:         id,
			Severity:   sev,
			Section:    section,
			Field:      field,
			Label:      label,
			Message:    msg,
			Suggestion: sug,
			FixValue:   fix,
		})
	}

	for _, spec := range formSchema {
		raw := values[spec.Name]
		v := strings.TrimSpace(raw)
		switch spec.Kind {
		case "text":
			if v == "" && spec.Name == "title" {
				add("blocking", spec.Section, spec.Name, spec.Label, "required",
					spec.Label+"不能为空", "", "")
			}
			if spec.MaxLen > 0 && len([]rune(v)) > spec.MaxLen {
				add("blocking", spec.Section, spec.Name, spec.Label, "maxlen",
					fmt.Sprintf("%s超过最大长度 %d 字符", spec.Label, spec.MaxLen),
					"截断到最大长度", truncateRunes(v, spec.MaxLen))
			}
			if spec.Name == "phone" && v != "" && !allDigits(v) {
				add("suggestion", spec.Section, spec.Name, spec.Label, "digits",
					"电话建议只包含数字", "移除非数字字符", onlyDigits(v))
			}
		case "email":
			if v == "" {
				add("blocking", spec.Section, spec.Name, spec.Label, "required",
					spec.Label+"不能为空", "", "")
			} else if _, err := mail.ParseAddress(v); err != nil {
				add("blocking", spec.Section, spec.Name, spec.Label, "format",
					"邮箱格式不正确", "", "")
			} else if strings.HasSuffix(v, "@example.com") {
				add("warning", spec.Section, spec.Name, spec.Label, "testdomain",
					"邮箱使用测试域名 example.com，可忽略", "", "")
			}
		case "number":
			if v == "" {
				add("blocking", spec.Section, spec.Name, spec.Label, "required",
					spec.Label+"不能为空", "", "")
				break
			}
			n, err := strconv.ParseFloat(v, 64)
			if err != nil {
				add("blocking", spec.Section, spec.Name, spec.Label, "nan",
					spec.Label+"必须是数字", "", "")
				break
			}
			if n < spec.Min {
				add("blocking", spec.Section, spec.Name, spec.Label, "min",
					fmt.Sprintf("%s不能小于 %v", spec.Label, spec.Min),
					fmt.Sprintf("调整为最小值 %v", spec.Min), trimFloat(spec.Min))
			}
			if n > spec.Max {
				add("blocking", spec.Section, spec.Name, spec.Label, "max",
					fmt.Sprintf("%s不能大于 %v", spec.Label, spec.Max),
					fmt.Sprintf("调整为最大值 %v", spec.Max), trimFloat(spec.Max))
			}
			if n == spec.Max {
				add("warning", spec.Section, spec.Name, spec.Label, "boundary",
					fmt.Sprintf("%s处于上限边界 %v，可忽略", spec.Label, spec.Max), "", "")
			}
		case "date":
			if v == "" {
				add("suggestion", spec.Section, spec.Name, spec.Label, "empty",
					"建议填写截止日期", "", "")
			}
		case "select":
			if v == "" {
				add("suggestion", spec.Section, spec.Name, spec.Label, "empty",
					"建议选择优先级", "设为 mid", "mid")
			} else {
				valid := false
				for _, o := range spec.Options {
					if o == v {
						valid = true
					}
				}
				if !valid {
					add("blocking", spec.Section, spec.Name, spec.Label, "option",
						"优先级取值非法", "设为 mid", "mid")
				}
			}
		}
	}

	// Cross-field boundary rule, derived per request like everything else.
	if strings.TrimSpace(values["due"]) == "" && values["priority"] == "high" {
		add("warning", "schedule", "due", "截止日期", "highnodue",
			"高优先级但未设截止日期，可忽略", "", "")
	}
	if issues == nil {
		issues = []Issue{}
	}
	return issues
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

func onlyDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func trimFloat(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}
