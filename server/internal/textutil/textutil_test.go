package textutil

import "testing"

func TestNormalize(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
		ok   bool
	}{
		{"zero width around", "\u200b剪髮\u200d", "剪髮", true},
		{"spaces around", "  剪髮 ", "剪髮", true},
		{"only zero width", "\ufeff\u2060", "", true},
		{"space inside zero width", "\u200b 剪髮 \u200b", "剪髮", true},
		{"zero width inside", "剪\u200c髮", "剪髮", true},
		{"newline inside", "剪\n髮", "", false},
		{"trailing newline", "剪髮\n", "剪髮", true},
		{"nul", "剪髮\x00", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Normalize(tt.in)
			if ok != tt.ok || got != tt.want {
				t.Fatalf("Normalize(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
			}
		})
	}
}
