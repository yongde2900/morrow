// Package designer 負責設計師身分和設計師申請。
package designer

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/db"
)

const (
	maxDisplayNameLength = 30
	maxShopNameLength    = 50
)

var instagramPattern = regexp.MustCompile(`^[a-z0-9._]{1,30}$`)

// Service 是 designer 領域對外的入口。
type Service struct {
	db    *db.DB
	store *store
}

// NewService 建立 designer.Service。
func NewService(d *db.DB) *Service {
	return &Service{db: d, store: &store{db: d}}
}

// Apply 送出一筆設計師申請。
// 已是設計師時回傳 ErrAlreadyDesigner，已有審核中的申請時回傳 ErrApplicationPending。
func (s *Service) Apply(ctx context.Context, userID uuid.UUID, in ApplicationInput) (*Application, error) {
	in, err := normalizeInput(in)
	if err != nil {
		return nil, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}

	var a *Application
	err = s.db.RunInTx(ctx, func(ctx context.Context) error {
		// 和同一個人的核准依序執行，避免已是設計師卻又多一筆審核中的申請。
		if err := s.store.lockUser(ctx, userID); err != nil {
			return err
		}
		exists, err := s.store.designerExists(ctx, userID)
		if err != nil {
			return err
		}
		if exists {
			return ErrAlreadyDesigner
		}
		// 拿到鎖之後才取時間，created_at 的順序就是申請寫入的順序。
		now := time.Now().UTC().Truncate(time.Microsecond)
		a = &Application{
			ID:          id,
			UserID:      userID,
			Status:      StatusPending,
			DisplayName: in.DisplayName,
			ShopName:    in.ShopName,
			Instagram:   in.Instagram,
			Skills:      in.Skills,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		return s.store.insertApplication(ctx, a)
	})
	if err != nil {
		return nil, err
	}
	return a, nil
}

// LatestApplication 回傳使用者最近一筆申請；從沒申請過時回傳 nil, nil。
func (s *Service) LatestApplication(ctx context.Context, userID uuid.UUID) (*Application, error) {
	return s.store.latestApplication(ctx, userID)
}

// IsDesigner 回傳使用者是不是設計師。
func (s *Service) IsDesigner(ctx context.Context, userID uuid.UUID) (bool, error) {
	return s.store.designerExists(ctx, userID)
}

// normalizeInput 驗證並正規化申請內容；多個欄位都錯時回傳第一個錯誤。
func normalizeInput(in ApplicationInput) (ApplicationInput, error) {
	out := ApplicationInput{
		DisplayName: strings.TrimSpace(in.DisplayName),
		ShopName:    strings.TrimSpace(in.ShopName),
		Instagram:   strings.ToLower(strings.TrimPrefix(strings.TrimSpace(in.Instagram), "@")),
		Skills:      slices.Clone(in.Skills),
	}
	if n := utf8.RuneCountInString(out.DisplayName); n < 1 || n > maxDisplayNameLength {
		return ApplicationInput{}, ErrInvalidDisplayName
	}
	if n := utf8.RuneCountInString(out.ShopName); n < 1 || n > maxShopNameLength {
		return ApplicationInput{}, ErrInvalidShopName
	}
	if !instagramPattern.MatchString(out.Instagram) {
		return ApplicationInput{}, ErrInvalidInstagram
	}
	if !validSkills(out.Skills) {
		return ApplicationInput{}, ErrInvalidSkills
	}
	slices.SortFunc(out.Skills, func(a, b Skill) int {
		return slices.Index(AllSkills, a) - slices.Index(AllSkills, b)
	})
	return out, nil
}

// validSkills 檢查至少一項、都在 AllSkills 內且不重複。
func validSkills(skills []Skill) bool {
	seen := make(map[Skill]bool, len(skills))
	for _, s := range skills {
		if seen[s] || !slices.Contains(AllSkills, s) {
			return false
		}
		seen[s] = true
	}
	return len(skills) > 0
}
