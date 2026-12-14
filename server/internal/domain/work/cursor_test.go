package work

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCursorRoundTrip(t *testing.T) {
	at := time.Date(2026, 12, 14, 8, 30, 15, 123456000, time.UTC)
	id := uuid.Must(uuid.NewV7())

	gotAt, gotID, err := decodeCursor(encodeCursor(at, id))
	if err != nil {
		t.Fatalf("decodeCursor() error = %v", err)
	}
	if !gotAt.Equal(at) || gotID != id {
		t.Errorf("decodeCursor() = %v, %v; want %v, %v", gotAt, gotID, at, id)
	}
}

func TestDecodeCursorRejectsInvalid(t *testing.T) {
	for name, s := range map[string]string{
		"empty":        "",
		"garbage":      "!!!not base64!!!",
		"no separator": "MTIz",
		"bad time":     "eC41NTBlODQwMC1lMjliLTQxZDQtYTcxNi00NDY2NTU0NDAwMDA",
		"bad id":       "MTIzLm5vdC1hLXV1aWQ",
	} {
		if _, _, err := decodeCursor(s); err == nil {
			t.Errorf("%s: decodeCursor(%q) error = nil", name, s)
		}
	}
}
