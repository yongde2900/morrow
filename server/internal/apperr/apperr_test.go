package apperr_test

import (
	"errors"
	"fmt"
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
