package designer

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

const maxBookingURLLength = 500

var (
	lineIDPattern = regexp.MustCompile(`^@?[a-z0-9._-]{4,20}$`)
	phonePattern  = regexp.MustCompile(`^\+?[0-9]{8,15}$`)
)

// Profile 回傳設計師頁的內容。
// 不是設計師或已被隱藏時回傳 ErrDesignerNotFound。
func (s *Service) Profile(ctx context.Context, userID uuid.UUID) (*Profile, error) {
	d, err := s.store.findVisibleDesigner(ctx, userID)
	if err != nil {
		return nil, err
	}
	items, err := s.store.serviceItems(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &Profile{Designer: *d, Services: items}, nil
}

// UpdateContact 整組取代聯繫方式，空字串清除該欄位。
// 不是設計師時回傳 ErrNotDesigner。
func (s *Service) UpdateContact(ctx context.Context, userID uuid.UUID, in ContactInput) (*Designer, error) {
	d, err := normalizeContact(in)
	if err != nil {
		return nil, err
	}
	d.UserID = userID
	d.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if err := s.store.updateContact(ctx, d); err != nil {
		return nil, err
	}
	return d, nil
}

// normalizeContact 驗證並正規化聯繫方式，回傳只填了聯繫欄位的 Designer；
// 多個欄位都錯時回傳第一個錯誤。
func normalizeContact(in ContactInput) (*Designer, error) {
	d := new(Designer)
	if v := strings.TrimSpace(in.LineID); v != "" {
		v = strings.ToLower(v)
		if !lineIDPattern.MatchString(v) {
			return nil, ErrInvalidLineID
		}
		d.LineID = &v
	}
	if v := strings.TrimSpace(in.Instagram); v != "" {
		v = normalizeInstagram(v)
		if !instagramPattern.MatchString(v) {
			return nil, ErrInvalidInstagram
		}
		d.Instagram = &v
	}
	if v := strings.TrimSpace(in.Phone); v != "" {
		v = strings.Map(func(r rune) rune {
			if r == '-' || unicode.IsSpace(r) {
				return -1
			}
			return r
		}, v)
		if !phonePattern.MatchString(v) {
			return nil, ErrInvalidPhone
		}
		d.Phone = &v
	}
	if v := strings.TrimSpace(in.BookingURL); v != "" {
		if !validBookingURL(v) {
			return nil, ErrInvalidBookingURL
		}
		d.BookingURL = &v
	}
	return d, nil
}

// validBookingURL 檢查是 https:// 開頭、有主機名稱、不超過長度上限的網址。
func validBookingURL(s string) bool {
	if !strings.HasPrefix(s, "https://") || utf8.RuneCountInString(s) > maxBookingURLLength {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && u.Hostname() != ""
}
