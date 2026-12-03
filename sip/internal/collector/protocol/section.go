package protocol

import (
	"bufio"
	"errors"
	"strings"
)

// 行协议：@@sip:begin → @@sip:section <name> → 原始文本 → @@sip:end
const (
	BeginPrefix   = "@@sip:begin"
	EndMarker     = "@@sip:end"
	SectionPrefix = "@@sip:section "
)

var (
	ErrTruncated  = errors.New("section stream truncated")
	ErrNoSections = errors.New("no sections found")
)

// ParseSections 解析远端输出为 section -> raw text。
func ParseSections(data string) (map[string]string, error) {
	sections := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	var current string
	var body strings.Builder
	started, ended := false, false

	flush := func() {
		if current == "" {
			return
		}
		sections[current] = strings.TrimRight(body.String(), "\r\n")
		current = ""
		body.Reset()
	}

	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		switch {
		case line == BeginPrefix:
			started = true
		case line == EndMarker:
			flush()
			ended = true
		case strings.HasPrefix(line, SectionPrefix):
			flush()
			current = strings.TrimSpace(strings.TrimPrefix(line, SectionPrefix))
		default:
			if current != "" {
				if body.Len() > 0 {
					body.WriteByte('\n')
				}
				body.WriteString(line)
			}
		}
		if ended {
			break
		}
	}
	flush()
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if started && !ended {
		return nil, ErrTruncated
	}
	if len(sections) == 0 {
		return nil, ErrNoSections
	}
	return sections, nil
}

// SectionName 拆分 section 前缀，返回类型与实例名（如 unit:nginx）。
func SectionName(name string) (kind, instance string) {
	if i := strings.IndexByte(name, ':'); i >= 0 {
		return name[:i], name[i+1:]
	}
	return name, ""
}
