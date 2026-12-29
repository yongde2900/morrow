// Package designer 負責設計師身分和設計師申請。
package designer

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/textutil"
)

const (
	maxDisplayNameLength = 30
	maxShopNameLength    = 50

	maxRejectionReasonLength = 200
)

var instagramPattern = regexp.MustCompile(`^[a-z0-9._]{1,30}$`)

// Service 是 designer 領域對外的入口。
type Service struct {
	db    *db.DB
	auth  *auth.Service
	store *store
}

// NewService 建立 designer.Service。
func NewService(d *db.DB, authSvc *auth.Service) *Service {
	return &Service{db: d, auth: authSvc, store: &store{db: d.Bun()}}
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
	err = s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		// 和同一個人的核准依序執行，避免已是設計師卻又多一筆審核中的申請。
		if err := st.lockUser(ctx, userID); err != nil {
			return err
		}
		exists, err := st.designerExists(ctx, userID)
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
		return st.insertApplication(ctx, a)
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

// ListPending 回傳所有審核中的申請，由舊到新。
func (s *Service) ListPending(ctx context.Context) ([]Application, error) {
	return s.store.pendingApplications(ctx)
}

// Approve 核准申請並建立設計師身分。帳號刪除中時建立的是隱藏的設計師，取消刪除後才出現。
// 申請不存在時回傳 ErrApplicationNotFound，已審核過時回傳 ErrApplicationNotPending。
func (s *Service) Approve(ctx context.Context, applicationID uuid.UUID) (*Application, error) {
	var a *Application
	err := s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		found, err := st.findApplication(ctx, applicationID)
		if err != nil {
			return err
		}
		pendingDeletion, err := s.lockAccount(ctx, tx, found.UserID)
		if err != nil {
			return err
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		a, err = st.reviewApplication(ctx, applicationID, StatusApproved, nil, now)
		if err != nil {
			return err
		}
		var hiddenAt *time.Time
		if pendingDeletion {
			hiddenAt = &now
		}
		return st.insertDesigner(ctx, &Designer{
			HiddenAt:      hiddenAt,
			UserID:        a.UserID,
			ApplicationID: a.ID,
			DisplayName:   a.DisplayName,
			Instagram:     &a.Instagram,
			Skills:        a.Skills,
			CreatedAt:     now,
			UpdatedAt:     now,
		})
	})
	if err != nil {
		return nil, err
	}
	return a, nil
}

// Reject 駁回申請；reason 去掉前後空白後需要 1 到 200 個字。
// 申請不存在時回傳 ErrApplicationNotFound，已審核過時回傳 ErrApplicationNotPending。
func (s *Service) Reject(ctx context.Context, applicationID uuid.UUID, reason string) (*Application, error) {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 1 || n > maxRejectionReasonLength {
		return nil, ErrInvalidRejectionReason
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	a, err := s.store.reviewApplication(ctx, applicationID, StatusRejected, &reason, now)
	if errors.Is(err, ErrApplicationNotPending) {
		// 沒有更新到任何一筆，再查一次區分「不存在」和「已審核過」。
		if _, err := s.store.findApplication(ctx, applicationID); err != nil {
			return nil, err
		}
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

// IsDesigner 回傳使用者是不是設計師。
func (s *Service) IsDesigner(ctx context.Context, userID uuid.UUID) (bool, error) {
	return s.store.designerExists(ctx, userID)
}

// DeleteUserData 刪除使用者在這個領域的所有資料；沒有資料不是錯誤。刪除的內容：
//   - 設計師身分（designers 的列，聯繫方式是它的欄位）
//   - 服務項目（由 designer_services 的 ON DELETE CASCADE 跟著 designers 一起刪）
//   - 所有申請（designer_applications）
//
// 在呼叫者的 tx 裡執行，和呼叫者的寫入一起提交。
func (s *Service) DeleteUserData(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	st := s.store.withTx(tx)
	// designers 參照 designer_applications，要先刪。
	if err := st.deleteDesigner(ctx, userID); err != nil {
		return err
	}
	return st.deleteApplications(ctx, userID)
}

// HideUser 在帳號刪除中隱藏使用者的設計師資料；不是設計師時什麼都不做。
// tx 必須是 auth 鎖住使用者列的交易，才不會和 Approve 交錯而漏掉剛建立的設計師。
func (s *Service) HideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return s.store.withTx(tx).setHiddenAt(ctx, userID, &now)
}

// UnhideUser 取消 HideUser 的隱藏；不是設計師時什麼都不做。tx 和 HideUser 一樣必須是 auth 的交易。
func (s *Service) UnhideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	return s.store.withTx(tx).setHiddenAt(ctx, userID, nil)
}

// ActiveDesigner 回傳目前可以操作的設計師；不是設計師或帳號刪除中（hidden_at 有值）時回傳 ErrNotDesigner。
func (s *Service) ActiveDesigner(ctx context.Context, userID uuid.UUID) (*Designer, error) {
	d, err := s.store.findVisibleDesigner(ctx, userID)
	if errors.Is(err, ErrDesignerNotFound) {
		return nil, ErrNotDesigner
	}
	return d, err
}

// LockActiveDesigner 在 tx 裡鎖住帳號直到交易結束，回傳可以操作的設計師；
// 不是設計師、被隱藏或帳號刪除中時回傳 ErrNotDesigner，使用者不存在時回傳 auth.ErrUnauthenticated。
// 給其他領域在交易裡寫入設計師的資料前使用，寫入期間帳號不會進入刪除中。
func (s *Service) LockActiveDesigner(ctx context.Context, tx bun.Tx, userID uuid.UUID) (*Designer, error) {
	pendingDeletion, err := s.lockAccount(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	if pendingDeletion {
		return nil, ErrNotDesigner
	}
	d, err := s.store.withTx(tx).findVisibleDesigner(ctx, userID)
	if errors.Is(err, ErrDesignerNotFound) {
		return nil, ErrNotDesigner
	}
	return d, err
}

// lockAccount 在 tx 裡依序取得帳號的鎖，回傳帳號是不是刪除中。
// 先鎖 auth 的使用者列（和帳號刪除、取消刪除依序執行），再取 designer 自己的鎖（和同一個人的 Apply 依序執行）；
// 順序和刪除流程一致才不會死鎖，所以要同時取兩個鎖的地方都透過這裡。
func (s *Service) lockAccount(ctx context.Context, tx bun.Tx, userID uuid.UUID) (pendingDeletion bool, err error) {
	pendingDeletion, err = s.auth.LockDeletionState(ctx, tx, userID)
	if err != nil {
		return false, err
	}
	return pendingDeletion, s.store.withTx(tx).lockUser(ctx, userID)
}

// Designer 回傳設計師，不看 hidden_at（帳號刪除中的設計師也回傳）；不是設計師時回傳 ErrDesignerNotFound。
func (s *Service) Designer(ctx context.Context, userID uuid.UUID) (*Designer, error) {
	return s.store.findDesigner(ctx, userID)
}

// DesignersByID 回傳 ids 對應的設計師，不看 hidden_at；不存在的 id 不在結果裡。
func (s *Service) DesignersByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Designer, error) {
	designers, err := s.store.findDesignersByUserID(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]Designer, len(designers))
	for _, d := range designers {
		byID[d.UserID] = d
	}
	return byID, nil
}

// normalizeInput 驗證並正規化申請內容；多個欄位都錯時回傳第一個錯誤。
func normalizeInput(in ApplicationInput) (ApplicationInput, error) {
	displayName, displayNameOK := textutil.Normalize(in.DisplayName)
	shopName, shopNameOK := textutil.Normalize(in.ShopName)
	out := ApplicationInput{
		DisplayName: displayName,
		ShopName:    shopName,
		Instagram:   normalizeInstagram(in.Instagram),
		Skills:      slices.Clone(in.Skills),
	}
	if n := utf8.RuneCountInString(out.DisplayName); !displayNameOK || n < 1 || n > maxDisplayNameLength {
		return ApplicationInput{}, ErrInvalidDisplayName
	}
	if n := utf8.RuneCountInString(out.ShopName); !shopNameOK || n < 1 || n > maxShopNameLength {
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

// normalizeInstagram 去掉頭尾空白和開頭的 @，轉成小寫。
func normalizeInstagram(s string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "@"))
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
