package work

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/yongde2900/morrow/server/internal/textutil"
)

const (
	maxDescriptionRunes = 300
	maxDescriptionLines = 10
	maxTags             = 5
	maxTagRunes         = 20
	maxCoverTimeMS      = 120_000
	maxVideoBytes       = 1 << 30
)

// normalizeDescription 逐行處理描述，保留換行；控制字元、超過 300 字或 10 行都拒絕。
func normalizeDescription(s string) (string, error) {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		n, ok := textutil.Normalize(line)
		if !ok {
			return "", ErrInvalidDescription
		}
		lines[i] = n
	}
	out := strings.TrimSpace(strings.Join(lines, "\n"))
	if utf8.RuneCountInString(out) > maxDescriptionRunes || strings.Count(out, "\n")+1 > maxDescriptionLines {
		return "", ErrInvalidDescription
	}
	return out, nil
}

// normalizeTags 回傳正規化、去重、保留第一次出現順序的標籤。
func normalizeTags(raw []string) ([]string, error) {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		tag, ok := normalizeTag(r)
		if !ok {
			return nil, ErrInvalidTag.WithExtensions(map[string]any{"detail": r})
		}
		if !seen[tag] {
			seen[tag] = true
			out = append(out, tag)
		}
	}
	if len(out) < 1 || len(out) > maxTags {
		return nil, ErrInvalidTags
	}
	return out, nil
}

// normalizeTagQuery 把搜尋字串正規化成和標籤相同的形式，但不檢查長度和字元。
func normalizeTagQuery(q string) string {
	s, _ := textutil.Normalize(strings.TrimPrefix(norm.NFKC.String(q), "#"))
	return strings.ToLower(s)
}

func normalizeTag(raw string) (string, bool) {
	s, ok := textutil.Normalize(strings.TrimPrefix(norm.NFKC.String(raw), "#"))
	s = strings.ToLower(s)
	if !ok || s == "" || utf8.RuneCountInString(s) > maxTagRunes ||
		strings.ContainsFunc(s, func(r rune) bool { return r == '#' || unicode.IsSpace(r) }) {
		return "", false
	}
	return s, true
}

func validateCoverTime(ms int) error {
	if ms < 0 || ms > maxCoverTimeMS {
		return ErrInvalidCoverTime
	}
	return nil
}

func validateSize(bytes int64) error {
	if bytes < 1 || bytes > maxVideoBytes {
		return ErrVideoTooLarge
	}
	return nil
}
