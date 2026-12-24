package cloudflare

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"
	"time"
)

// testSigningKey 產生一把 2048 bits 的 key，回傳 key 和 Cloudflare 格式（base64 的 PEM）的字串。
func testSigningKey(t *testing.T, pkcs8 bool) (*rsa.PrivateKey, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}
	if pkcs8 {
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		block = &pem.Block{Type: "PRIVATE KEY", Bytes: der}
	}
	return key, base64.StdEncoding.EncodeToString(pem.EncodeToMemory(block))
}

func TestParseSigningKey(t *testing.T) {
	for _, pkcs8 := range []bool{false, true} {
		key, encoded := testSigningKey(t, pkcs8)
		got, err := ParseSigningKey(encoded)
		if err != nil || !got.Equal(key) {
			t.Fatalf("pkcs8=%v: ParseSigningKey() = %v, %v", pkcs8, got, err)
		}
	}
	small, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	smallPEM := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(small)}))
	for name, encoded := range map[string]string{
		"not base64": "%%%",
		"not pem":    base64.StdEncoding.EncodeToString([]byte("hello")),
		"bad der":    base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: []byte("x")})),
		"too small":  smallPEM,
	} {
		if _, err := ParseSigningKey(encoded); err == nil {
			t.Errorf("%s: ParseSigningKey() error = nil, want an error", name)
		}
	}
}

func TestSignedURLs(t *testing.T) {
	key, _ := testSigningKey(t, false)
	s := NewStream(StreamConfig{CustomerCode: "abc", SigningKeyID: "kid-1", SigningKey: key}, nil)
	exp := time.Unix(1_900_000_000, 0)

	playback := s.SignedPlaybackURL("vid-1", exp)
	thumb := s.SignedThumbnailURL("vid-1", 1500*time.Millisecond, exp)

	const host = "https://customer-abc.cloudflarestream.com/"
	token, ok := strings.CutSuffix(strings.TrimPrefix(playback, host), "/manifest/video.m3u8")
	if !ok || !strings.HasPrefix(playback, host) {
		t.Fatalf("playback = %q", playback)
	}
	if want := host + token + "/thumbnails/thumbnail.jpg?time=1.5s"; thumb != want {
		t.Fatalf("thumbnail = %q, want %q", thumb, want)
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token = %q, want three parts", token)
	}
	var header, claims map[string]any
	decode := func(s string, v any) {
		b, err := base64.RawURLEncoding.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	decode(parts[0], &header)
	decode(parts[1], &claims)
	if header["alg"] != "RS256" || header["kid"] != "kid-1" {
		t.Errorf("header = %v", header)
	}
	if claims["sub"] != "vid-1" || claims["kid"] != "kid-1" || claims["exp"] != float64(1_900_000_000) {
		t.Errorf("claims = %v", claims)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
		t.Errorf("signature does not verify: %v", err)
	}
}
