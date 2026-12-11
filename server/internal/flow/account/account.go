// Package account 負責跨領域的帳號生命週期：申請刪除、取消和到期後永久刪除。
package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
)

const (
	purgeBatchSize = 100
	// 定期工作每天會再排一次，失敗的工作不需要重試太多次。
	purgeMaxAttempts = 3
)

// PurgeArgs 是永久刪除到期帳號的 River 工作參數。
type PurgeArgs struct{}

// Kind 實作 river.JobArgs。
func (PurgeArgs) Kind() string { return "account_purge" }

// InsertOpts 實作 river.JobArgsWithInsertOpts。
func (PurgeArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: purgeMaxAttempts}
}

// Service 是 account 流程對外的入口。
type Service struct {
	auth     *auth.Service
	designer *designer.Service
}

// NewService 建立 account.Service。
func NewService(authSvc *auth.Service, designerSvc *designer.Service) *Service {
	return &Service{auth: authSvc, designer: designerSvc}
}

// RequestDeletion 申請刪除目前登入使用者的帳號，回傳預定刪除時間。見 auth.Service.RequestDeletion。
func (s *Service) RequestDeletion(ctx context.Context, password string) (time.Time, error) {
	return s.auth.RequestDeletion(ctx, password, hide)
}

// CancelDeletion 用取消憑證取消刪除並登入。見 auth.Service.CancelDeletion。
func (s *Service) CancelDeletion(ctx context.Context, cancelToken string) (*auth.AuthResult, error) {
	return s.auth.CancelDeletion(ctx, cancelToken, unhide)
}

// 目前沒有需要在刪除中隱藏的公開資料。
func hide(context.Context, uuid.UUID) error   { return nil }
func unhide(context.Context, uuid.UUID) error { return nil }

// Purge 永久刪除預定刪除時間不晚於 now 的帳號和它的資料，回傳刪除的帳號數。
// 單一帳號失敗時記 log 並繼續處理其他帳號，最後把所有錯誤合併回傳。
// ctx 被取消或逾時時停止，回傳的錯誤包含 ctx.Err()。
func (s *Service) Purge(ctx context.Context, now time.Time) (int, error) {
	purged := 0
	var errs []error
	// 游標往後走，刪除失敗的帳號這次不會再被取出，也不會擋住後面的帳號。
	after := uuid.Nil
	for {
		ids, err := s.auth.UsersDueForDeletion(ctx, now, after, purgeBatchSize)
		if err != nil {
			return purged, errors.Join(append(errs, err)...)
		}
		for _, id := range ids {
			// context 結束後剩下的帳號都會失敗，直接停止。
			if err := ctx.Err(); err != nil {
				return purged, errors.Join(append(errs, err)...)
			}
			ok, err := s.auth.PurgeIfDue(ctx, id, now, func(ctx context.Context) error {
				return s.designer.DeleteUserData(ctx, id)
			})
			// ok 而且 err 不是 nil：帳號已刪除，但撤銷 session 失敗。
			if ok {
				purged++
			}
			if err != nil {
				slog.ErrorContext(ctx, "purge account", "user_id", id, "deleted", ok, "error", err)
				errs = append(errs, fmt.Errorf("account: purge %s: %w", id, err))
			}
		}
		if len(ids) < purgeBatchSize {
			return purged, errors.Join(errs...)
		}
		after = ids[len(ids)-1]
	}
}
