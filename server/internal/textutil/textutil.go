// Package textutil 是和領域無關的文字工具。
package textutil

import (
	"strings"
	"unicode"
)

// zeroWidthRemover 移除看不見的零寬字元（U+200B–U+200D、U+2060、U+FEFF）。
var zeroWidthRemover = strings.NewReplacer("\u200b", "", "\u200c", "", "\u200d", "", "\u2060", "", "\ufeff", "")

// Normalize 移除零寬字元和頭尾空白。
// 中間含控制字元（NUL、換行、tab 等）時 ok 為 false。
func Normalize(s string) (string, bool) {
	s = strings.TrimSpace(zeroWidthRemover.Replace(s))
	if strings.ContainsFunc(s, unicode.IsControl) {
		return "", false
	}
	return s, true
}
