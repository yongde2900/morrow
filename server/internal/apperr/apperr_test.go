package apperr_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/yongde2900/morrow/server/internal/apperr"
)

func TestErrorIsFoundThroughWrapping(t *testing.T) {
	want := apperr.New("EMAIL_TAKEN", 409, "這個 email 已經註冊過")
	err := fmt.Errorf("register: %w", want)

	var got *apperr.Error
	if !errors.As(err, &got) {
		t.Fatal("errors.As() = false, want true")
	}
	if got.Code != "EMAIL_TAKEN" || got.Status != 409 || got.Title != "這個 email 已經註冊過" {
		t.Fatalf("got %+v", got)
	}
	if !errors.Is(err, want) {
		t.Fatal("errors.Is() = false, want true")
	}
}

func TestErrorMessageIncludesCode(t *testing.T) {
	if got := apperr.New("X", 400, "標題").Error(); got != "X: 標題" {
		t.Fatalf("Error() = %q, want %q", got, "X: 標題")
	}
}

func TestWithExtensionsReturnsCopy(t *testing.T) {
	base := apperr.New("PENDING", 403, "刪除中")

	got := base.WithExtensions(map[string]any{"token": "abc"})

	if got == base || base.Extensions != nil {
		t.Fatalf("base = %+v, want unchanged", base)
	}
	if got.Code != "PENDING" || got.Status != 403 || got.Title != "刪除中" || got.Extensions["token"] != "abc" {
		t.Fatalf("got %+v", got)
	}
}

func TestIsMatchesByCode(t *testing.T) {
	base := apperr.New("PENDING", 403, "刪除中")
	err := fmt.Errorf("login: %w", base.WithExtensions(map[string]any{"token": "abc"}))

	if !errors.Is(err, base) {
		t.Fatal("errors.Is(copy, base) = false, want true")
	}
	if errors.Is(err, apperr.New("OTHER", 403, "刪除中")) {
		t.Fatal("errors.Is() with another code = true, want false")
	}
	var got *apperr.Error
	if !errors.As(err, &got) || got.Extensions["token"] != "abc" {
		t.Fatalf("errors.As() = %+v, want Extensions", got)
	}
}

func TestIsWithNilTargetIsFalse(t *testing.T) {
	var target *apperr.Error

	if errors.Is(apperr.New("PENDING", 403, "刪除中"), target) {
		t.Fatal("errors.Is(err, nil *Error) = true, want false")
	}
}

func TestCodesListsEveryCreatedCodeOnce(t *testing.T) {
	apperr.New("ZZ_CODES_TEST_B", 400, "b")
	apperr.New("ZZ_CODES_TEST_A", 400, "a")
	apperr.New("ZZ_CODES_TEST_A", 409, "a again")

	got := apperr.Codes()
	if !slices.IsSorted(got) {
		t.Fatalf("Codes() = %v, want sorted", got)
	}
	a, b := 0, 0
	for _, c := range got {
		switch c {
		case "ZZ_CODES_TEST_A":
			a++
		case "ZZ_CODES_TEST_B":
			b++
		}
	}
	if a != 1 || b != 1 {
		t.Fatalf("Codes() has ZZ_CODES_TEST_A %d times and ZZ_CODES_TEST_B %d times, want 1 each", a, b)
	}
}
