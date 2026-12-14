package cloudflare

import (
	"errors"
	"testing"
	"time"
)

const (
	testSecret = "whsec"
	testBody   = `{"uid":"v1","readyToStream":true,"status":{"state":"ready"},"duration":12.5,"input":{"width":1080,"height":1920}}`
)

var testNow = time.Unix(1_800_000_000, 0)

func TestParseWebhook(t *testing.T) {
	header := SignWebhook([]byte(testBody), testSecret, testNow)
	got, err := ParseWebhook([]byte(header), []byte(testBody), testSecret, testNow)
	if err != nil {
		t.Fatal(err)
	}
	want := Event{VideoID: "v1", Ready: true, Duration: 12500 * time.Millisecond, Width: 1080, Height: 1920}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseWebhookFailedVideo(t *testing.T) {
	body := `{"uid":"v2","readyToStream":false,"status":{"state":"error","errorReasonCode":"ERR_MALFORMED_VIDEO","errorReasonText":"bad"}}`
	got, err := ParseWebhook([]byte(SignWebhook([]byte(body), testSecret, testNow)), []byte(body), testSecret, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Event{VideoID: "v2", Failed: true}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseWebhookAcceptsEdgeOfTolerance(t *testing.T) {
	header := SignWebhook([]byte(testBody), testSecret, testNow)
	for _, now := range []time.Time{testNow.Add(5 * time.Minute), testNow.Add(-5 * time.Minute)} {
		if _, err := ParseWebhook([]byte(header), []byte(testBody), testSecret, now); err != nil {
			t.Errorf("now = %v: %v", now, err)
		}
	}
}

func TestParseWebhookRejects(t *testing.T) {
	valid := SignWebhook([]byte(testBody), testSecret, testNow)
	for _, tc := range []struct {
		name   string
		header string
		body   string
		secret string
		now    time.Time
	}{
		{"wrong secret", valid, testBody, "other", testNow},
		{"tampered body", valid, testBody + " ", testSecret, testNow},
		{"too old", valid, testBody, testSecret, testNow.Add(5*time.Minute + time.Second)},
		{"too new", valid, testBody, testSecret, testNow.Add(-5*time.Minute - time.Second)},
		{"no header", "", testBody, testSecret, testNow},
		{"bad time", "time=abc,sig1=00", testBody, testSecret, testNow},
		{"no sig1", "time=1800000000", testBody, testSecret, testNow},
		{"sig not hex", "time=1800000000,sig1=zz", testBody, testSecret, testNow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseWebhook([]byte(tc.header), []byte(tc.body), tc.secret, tc.now); !errors.Is(err, ErrInvalidSignature) {
				t.Errorf("err = %v, want ErrInvalidSignature", err)
			}
		})
	}
}

func TestParseWebhookBadJSON(t *testing.T) {
	body := []byte("not json")
	_, err := ParseWebhook([]byte(SignWebhook(body, testSecret, testNow)), body, testSecret, testNow)
	if err == nil || errors.Is(err, ErrInvalidSignature) {
		t.Errorf("err = %v, want a parse error that is not ErrInvalidSignature", err)
	}
}
