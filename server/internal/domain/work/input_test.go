package work

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/yongde2900/morrow/server/internal/apperr"
)

func TestNormalizeDescription(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{"empty is valid", "", "", false},
		{"trims lines and the whole text", "  第一行\n第二行  ", "第一行\n第二行", false},
		{"300 runes", strings.Repeat("字", 300), strings.Repeat("字", 300), false},
		{"301 runes", strings.Repeat("字", 301), "", true},
		{"10 lines", strings.TrimSuffix(strings.Repeat("a\n", 10), "\n"), strings.TrimSuffix(strings.Repeat("a\n", 10), "\n"), false},
		{"11 lines", strings.TrimSuffix(strings.Repeat("a\n", 11), "\n"), "", true},
		{"tab", "a\tb", "", true},
		{"NUL", "a\x00b", "", true},
		{"zero width characters are removed", "a\u200bb\n\ufeffc", "ab\nc", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeDescription(tt.in)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidDescription) {
					t.Fatalf("error = %v, want ErrInvalidDescription", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNormalizeTags(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{"duplicates merge", []string{"#層次剪", "層次剪"}, []string{"層次剪"}},
		{"full width to half width", []string{"ＡＢＣ"}, []string{"abc"}},
		{"lower case", []string{"#Korean"}, []string{"korean"}},
		{"keeps first-seen order", []string{"b", "a", "B"}, []string{"b", "a"}},
		{"six that dedupe to five", []string{"a", "b", "c", "d", "e", "#A"}, []string{"a", "b", "c", "d", "e"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeTags(tt.in)
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNormalizeTagsInvalidCount(t *testing.T) {
	for name, in := range map[string][]string{
		"empty":    {},
		"nil":      nil,
		"six tags": {"a", "b", "c", "d", "e", "f"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := normalizeTags(in); !errors.Is(err, ErrInvalidTags) {
				t.Fatalf("error = %v, want ErrInvalidTags", err)
			}
		})
	}
}

func TestNormalizeTagsInvalidTag(t *testing.T) {
	for _, bad := range []string{"層次 剪", "a#b", "#", strings.Repeat("字", 21)} {
		t.Run(bad, func(t *testing.T) {
			_, err := normalizeTags([]string{"ok", bad})
			if !errors.Is(err, ErrInvalidTag) {
				t.Fatalf("error = %v, want ErrInvalidTag", err)
			}
			var ae *apperr.Error
			if !errors.As(err, &ae) {
				t.Fatalf("error = %v, want *apperr.Error", err)
			}
			if got := ae.Extensions["detail"]; got != bad {
				t.Errorf("detail = %v, want %q", got, bad)
			}
		})
	}
}

func TestNormalizeTagsTwentyRunesIsValid(t *testing.T) {
	tag := strings.Repeat("字", 20)
	got, err := normalizeTags([]string{tag})
	if err != nil || !reflect.DeepEqual(got, []string{tag}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestNormalizeTagQuery(t *testing.T) {
	tests := map[string]string{
		"#Korean":               "korean",
		"ＡＢＣ":                   "abc",
		"  層次剪  ":               "層次剪",
		"a b#":                  "a b#",                  // 不檢查字元
		strings.Repeat("a", 50): strings.Repeat("a", 50), // 不檢查長度
	}
	for in, want := range tests {
		if got := normalizeTagQuery(in); got != want {
			t.Errorf("normalizeTagQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateCoverTime(t *testing.T) {
	for _, ms := range []int{0, 120000} {
		if err := validateCoverTime(ms); err != nil {
			t.Errorf("validateCoverTime(%d) = %v", ms, err)
		}
	}
	for _, ms := range []int{-1, 120001} {
		if err := validateCoverTime(ms); !errors.Is(err, ErrInvalidCoverTime) {
			t.Errorf("validateCoverTime(%d) = %v, want ErrInvalidCoverTime", ms, err)
		}
	}
}

func TestValidateSize(t *testing.T) {
	for _, n := range []int64{1, 1 << 30} {
		if err := validateSize(n); err != nil {
			t.Errorf("validateSize(%d) = %v", n, err)
		}
	}
	for _, n := range []int64{0, 1<<30 + 1} {
		if err := validateSize(n); !errors.Is(err, ErrVideoTooLarge) {
			t.Errorf("validateSize(%d) = %v, want ErrVideoTooLarge", n, err)
		}
	}
}
