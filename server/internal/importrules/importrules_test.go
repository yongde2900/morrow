// Package importrules 只有測試：依根目錄 CLAUDE.md「後端分層」的 import 規則表，檢查 internal/ 底下每個 package 的 import。
// 改規則表時，這裡的 domainDeps 和 allowed 一起改。
package importrules

import (
	"os/exec"
	"strings"
	"testing"
)

const prefix = "github.com/yongde2900/morrow/server/internal/"

// domainDeps 是各領域可以 import 的領域：依賴方向圖上直接或間接到達的。
var domainDeps = map[string][]string{
	"auth":       nil,
	"designer":   {"auth"},
	"shop":       {"designer", "auth"},
	"work":       {"designer", "auth", "moderation"},
	"social":     {"work", "designer", "auth", "moderation"},
	"moderation": nil,
}

// allowed 回傳 pkg（省略 prefix）可以 import 的 internal package；ok 為 false 表示規則表沒有這個 package。
func allowed(pkg string) (prefixes []string, ok bool) {
	shared := []string{"apperr", "textutil"}
	top, rest, _ := strings.Cut(pkg, "/")
	switch top {
	case "domain":
		name, _, _ := strings.Cut(rest, "/")
		deps, ok := domainDeps[name]
		if !ok {
			return nil, false
		}
		p := append(shared, "platform")
		for _, d := range deps {
			p = append(p, "domain/"+d)
		}
		return p, true
	case "flow":
		return append(shared, "domain", "platform"), true
	case "handler":
		return append(shared, "domain", "flow", "platform", "api/gen"), true
	case "worker":
		return append(shared, "domain", "flow", "platform"), true
	case "platform":
		return append(shared, "platform"), true
	case "apperr", "textutil", "api", "importrules":
		return nil, true
	}
	return nil, false
}

// permits 回報 pkg 能不能 import imp（兩者都省略 prefix）。外部測試 package（xxx_test）import 自己也算可以。
func permits(pkg, imp string) (ok, known bool) {
	if imp == pkg {
		return true, true
	}
	prefixes, known := allowed(pkg)
	for _, p := range prefixes {
		if imp == p || strings.HasPrefix(imp, p+"/") {
			return true, known
		}
	}
	return false, known
}

func TestImports(t *testing.T) {
	out, err := exec.Command("go", "list", "-f",
		`{{.ImportPath}} {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}`,
		prefix+"...").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		pkg := strings.TrimPrefix(fields[0], prefix)
		if _, known := allowed(pkg); !known {
			t.Errorf("%s 不在規則表裡：先在 CLAUDE.md 和這個測試加上它的規則", pkg)
			continue
		}
		for _, imp := range fields[1:] {
			if !strings.HasPrefix(imp, prefix) {
				continue
			}
			imp = strings.TrimPrefix(imp, prefix)
			if ok, _ := permits(pkg, imp); !ok {
				t.Errorf("%s 不可以 import %s（見 CLAUDE.md 的 import 規則）", pkg, imp)
			}
		}
	}
}

func TestPermits(t *testing.T) {
	tests := []struct {
		pkg, imp string
		want     bool
	}{
		{"domain/work", "domain/moderation", true},
		{"domain/work", "platform/db/dbtest", true},
		{"domain/shop", "domain/auth", true},
		{"domain/designer", "domain/work", false},
		{"domain/moderation", "domain/auth", false},
		{"domain/work", "flow/account", false},
		{"domain/work", "api/gen", false},
		{"flow/account", "flow/enforcement", false},
		{"flow/account", "handler", false},
		{"handler", "worker", false},
		{"handler", "api/gen", true},
		{"worker", "api/gen", false},
		{"platform/river", "platform/db", true},
		{"platform/db", "domain/auth", false},
		{"apperr", "textutil", false},
		{"handler", "handler", true},
	}
	for _, tt := range tests {
		if got, _ := permits(tt.pkg, tt.imp); got != tt.want {
			t.Errorf("permits(%q, %q) = %v, want %v", tt.pkg, tt.imp, got, tt.want)
		}
	}
}
