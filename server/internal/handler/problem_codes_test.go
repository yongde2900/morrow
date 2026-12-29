package handler

import (
	"slices"
	"testing"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/apperr"
)

// 在任何測試函式執行前取快照：package 變數在 import 的 package 初始化之後、測試開始之前求值，
// 測試裡用 apperr.New 建立的假錯誤碼（例如 "X"）不會混進來。
var registeredCodes = apperr.Codes()

func TestEveryErrorCodeIsInTheSpec(t *testing.T) {
	for _, code := range registeredCodes {
		if !gen.ProblemCode(code).Valid() {
			t.Errorf("%s 沒有列在 api/openapi.yaml 的 ProblemCode", code)
		}
	}
}

func TestEverySpecErrorCodeIsUsed(t *testing.T) {
	spec, err := gen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	schema := spec.Components.Schemas["ProblemCode"]
	if schema == nil || schema.Value == nil || len(schema.Value.Enum) == 0 {
		t.Fatal("api/openapi.yaml 沒有 ProblemCode enum")
	}
	for _, v := range schema.Value.Enum {
		code, _ := v.(string)
		if !slices.Contains(registeredCodes, code) {
			t.Errorf("ProblemCode 的 %v 沒有任何程式用 apperr.New 建立", v)
		}
	}
}
