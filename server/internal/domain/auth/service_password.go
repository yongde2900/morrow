package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"github.com/yongde2900/morrow/server/internal/textutil"
)

const (
	argonTime    = 1
	argonMemory  = 64 * 1024 // KiB
	argonThreads = 4
	argonKeyLen  = 32
	argonSaltLen = 16

	maxArgonMemory = 1024 * 1024 // KiB（1 GiB），超過視為雜湊損壞
)

var errMalformedHash = errors.New("auth: malformed password hash")

// dummyHash 給「email 不存在」的登入做一次同樣成本的比對，讓回應時間和密碼錯誤時相近。
var dummyHash = sync.OnceValue(func() string {
	h, err := hashPassword("morrow-timing-equalizer")
	if err != nil {
		panic(err)
	}
	return h
})

// normalizeEmail 去掉前後空白並轉小寫，再檢查格式。
func normalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > maxEmailLength {
		return "", ErrInvalidEmail
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Name != "" || addr.Address != email {
		return "", ErrInvalidEmail
	}
	return email, nil
}

func validatePassword(password string) error {
	if n := utf8.RuneCountInString(password); n < 8 || n > 128 {
		return ErrWeakPassword
	}
	return nil
}

// hashPassword 用 argon2id 雜湊密碼，回傳 PHC 格式字串。
func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// verifyPassword 用雜湊裡記錄的參數重新計算，並以常數時間比較。
func verifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errMalformedHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errMalformedHash
	}
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false, errMalformedHash
	}
	if memory < 1 || memory > maxArgonMemory || time < 1 || threads < 1 {
		return false, errMalformedHash
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, errMalformedHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, errMalformedHash
	}
	got := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// normalizeNickname 經過 textutil.Normalize 之後要有 1 到 30 個字。
func normalizeNickname(raw string) (string, error) {
	nickname, ok := textutil.Normalize(raw)
	if n := utf8.RuneCountInString(nickname); !ok || n < 1 || n > maxNicknameLength {
		return "", ErrInvalidNickname
	}
	return nickname, nil
}

// defaultNickname 是 email 的 @ 前面那段，截到 30 個字；和 add_user_nickname migration 的回填規則一樣。
func defaultNickname(email string) string {
	local, _, _ := strings.Cut(email, "@")
	if r := []rune(local); len(r) > maxNicknameLength {
		return string(r[:maxNicknameLength])
	}
	return local
}
