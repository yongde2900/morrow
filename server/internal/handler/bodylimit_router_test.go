package handler_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestOversizedBodyIsRejectedBeforeValidation(t *testing.T) {
	srv, _ := newServer(t)
	body := `{"email":"amy@example.com","password":"` + strings.Repeat("a", 2<<20) + `"}`

	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/register", "", body), http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE")
}
