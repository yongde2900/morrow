package cloudflare

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"strconv"
	"time"
)

const minSigningKeyBits = 2048

// ParseSigningKey 解析 POST /stream/keys 回應的 pem 欄位（base64 編碼的 PEM 私鑰）。
func ParseSigningKey(encoded string) (*rsa.PrivateKey, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("cloudflare: signing key is not base64: %w", err)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("cloudflare: signing key is not PEM")
	}
	var key *rsa.PrivateKey
	switch block.Type {
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "PRIVATE KEY":
		var parsed any
		if parsed, err = x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
			var ok bool
			if key, ok = parsed.(*rsa.PrivateKey); !ok {
				err = errors.New("not an RSA key")
			}
		}
	default:
		err = fmt.Errorf("unexpected PEM type %q", block.Type)
	}
	if err != nil {
		return nil, fmt.Errorf("cloudflare: parse signing key: %w", err)
	}
	if key.N.BitLen() < minSigningKeyBits {
		return nil, fmt.Errorf("cloudflare: signing key has %d bits, want at least %d", key.N.BitLen(), minSigningKeyBits)
	}
	if err := key.Validate(); err != nil {
		return nil, fmt.Errorf("cloudflare: invalid signing key: %w", err)
	}
	return key, nil
}

// SignedPlaybackURL 回傳需要簽章的影片也能用的 HLS 網址，到 exp 失效；不呼叫 API。
func (s *Stream) SignedPlaybackURL(videoID string, exp time.Time) string {
	return s.host() + s.token(videoID, exp) + "/manifest/video.m3u8"
}

// SignedThumbnailURL 回傳需要簽章的影片也能用的縮圖網址，到 exp 失效；不呼叫 API。
func (s *Stream) SignedThumbnailURL(videoID string, at time.Duration, exp time.Time) string {
	return s.host() + s.token(videoID, exp) + "/thumbnails/thumbnail.jpg?time=" + strconv.FormatFloat(at.Seconds(), 'f', -1, 64) + "s"
}

// token 是 Cloudflare 的簽章 token：RS256 的 JWT，sub 是影片 id。
func (s *Stream) token(videoID string, exp time.Time) string {
	enc := base64.RawURLEncoding
	header, _ := json.Marshal(struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}{"RS256", s.cfg.SigningKeyID})
	claims, _ := json.Marshal(struct {
		Sub string `json:"sub"`
		Kid string `json:"kid"`
		Exp int64  `json:"exp"`
	}{videoID, s.cfg.SigningKeyID, exp.Unix()})
	unsigned := enc.EncodeToString(header) + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(unsigned))
	// nil rand：PKCS#1 v1.5 簽章是確定性的。ParseSigningKey 已確認 key 有效且夠大，這裡只有程式錯誤才會失敗。
	sig, err := rsa.SignPKCS1v15(nil, s.cfg.SigningKey, crypto.SHA256, sum[:])
	if err != nil {
		panic(fmt.Sprintf("cloudflare: sign token: %v", err))
	}
	return unsigned + "." + enc.EncodeToString(sig)
}
