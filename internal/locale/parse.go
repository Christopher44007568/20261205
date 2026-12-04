package locale

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Flattened 是扁平化后的资源包：键为点号路径（如 "menu.file.open"），
// 值为叶子字符串。嵌套对象会被递归展开。
type Flattened struct {
	Keys []string          `json:"keys"`
	Data map[string]string `json:"data"`
}

// ParsePackage 解析一份 JSON 资源包内容。
// 返回的 ParseError 仅描述该包自身的语法/结构问题，调用方据此隔离该包，
// 不得让单个包的错误中断其余包的解析。
func ParsePackage(content string) (*Flattened, *ParseError) {
	var root any
	dec := json.NewDecoder(bytes.NewReader([]byte(content)))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		return nil, &ParseError{Message: err.Error(), Offset: parseOffset(err)}
	}
	// 拒绝尾随垃圾，避免把多段 JSON 当成一个资源包静默接受。
	if dec.More() {
		return nil, &ParseError{Message: "multiple JSON values: resource file must contain a single object"}
	}

	obj, ok := root.(map[string]any)
	if !ok {
		return nil, &ParseError{Message: "resource file root must be a JSON object"}
	}

	out := &Flattened{Data: make(map[string]string)}
	if perr := flatten(obj, "", out); perr != nil {
		return nil, perr
	}
	out.Keys = make([]string, 0, len(out.Data))
	for k := range out.Data {
		out.Keys = append(out.Keys, k)
	}
	sort.Strings(out.Keys)
	return out, nil
}

func parseOffset(err error) int64 {
	var se *json.SyntaxError
	if ok := asError(err, &se); ok {
		return se.Offset
	}
	var ute *json.UnmarshalTypeError
	if ok := asError(err, &ute); ok {
		return ute.Offset
	}
	return 0
}

func asError(err error, target any) bool {
	switch t := target.(type) {
	case **json.SyntaxError:
		if e, ok := err.(*json.SyntaxError); ok {
			*t = e
			return true
		}
	case **json.UnmarshalTypeError:
		if e, ok := err.(*json.UnmarshalTypeError); ok {
			*t = e
			return true
		}
	}
	return false
}

func flatten(obj map[string]any, prefix string, out *Flattened) *ParseError {
	// 保证同层键的确定性顺序，错误信息与输出稳定。
	names := make([]string, 0, len(obj))
	for name := range obj {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		switch v := obj[name].(type) {
		case map[string]any:
			if perr := flatten(v, path, out); perr != nil {
				return perr
			}
		case string:
			out.Data[path] = v
		case nil:
			out.Data[path] = ""
		case bool:
			out.Data[path] = strconv.FormatBool(v)
		case json.Number:
			out.Data[path] = v.String()
		default:
			return &ParseError{
				Message: fmt.Sprintf("key %q: leaf value must be string, number, boolean or null", path),
			}
		}
	}
	return nil
}
