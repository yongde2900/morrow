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
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/domain/work"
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

// userData 是存使用者資料的領域：刪除中隱藏、取消刪除時恢復、到期時刪除。
type userData interface {
	HideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error
	UnhideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error
	DeleteUserData(ctx context.Context, tx bun.Tx, userID uuid.UUID) error
}

// Service 是 account 流程對外的入口。
type Service struct {
	auth *auth.Service
	// participants 依領域依賴方向排序，被依賴的在前；新的領域照這個順序加進 NewService。
	participants []userData
	// pause 是到期刪除時兩個帳號之間的停頓。
	pause time.Duration
	// sleep 等待指定的時間，ctx 先結束時回傳 ctx.Err()。
	sleep func(ctx context.Context, d time.Duration) error
}

// NewService 建立 account.Service。pause 是 Purge 在兩個帳號之間的停頓，0 表示不停。
func NewService(authSvc *auth.Service, designerSvc *designer.Service, workSvc *work.Service, pause time.Duration) *Service {
	return &Service{
		auth:         authSvc,
		participants: []userData{designerSvc, workSvc},
		pause:        pause,
		sleep:        sleep,
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// RequestDeletion 申請刪除目前登入使用者的帳號，回傳預定刪除時間。見 auth.Service.RequestDeletion。
func (s *Service) RequestDeletion(ctx context.Context, password string) (time.Time, error) {
	return s.auth.RequestDeletion(ctx, password, s.hideUser)
}

// hideUser 隱藏刪除中帳號在各領域的資料；tx 是 auth 開的交易。
func (s *Service) hideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	for _, p := range s.participants {
		if err := p.HideUser(ctx, tx, userID); err != nil {
			return err
		}
	}
	return nil
}

// unhideUser 取消 hideUser。
func (s *Service) unhideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	for _, p := range s.participants {
		if err := p.UnhideUser(ctx, tx, userID); err != nil {
			return err
		}
	}
	return nil
}

// deleteUserData 刪除帳號在各領域的資料。從清單最後往前刪：後面的領域參照前面的資料，被參照的最後刪。
func (s *Service) deleteUserData(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	for i := len(s.participants) - 1; i >= 0; i-- {
		if err := s.participants[i].DeleteUserData(ctx, tx, userID); err != nil {
			return err
		}
	}
	return nil
}

// CancelDeletion 用取消憑證取消刪除並登入。見 auth.Service.CancelDeletion。
func (s *Service) CancelDeletion(ctx context.Context, cancelToken string) (*auth.AuthResult, error) {
	return s.auth.CancelDeletion(ctx, cancelToken, s.unhideUser)
}

// PurgeResult 是一次 Purge 的統計。
type PurgeResult struct {
	// Purged 是刪除的帳號數，包含刪除後撤銷 session 失敗的帳號。
	Purged int
	// Failed 是到期但沒有刪成的帳號數。
	// 只算有嘗試刪除但失敗的帳號；ctx 結束或取清單失敗而沒處理到的帳號不算。
	Failed int
}

// Purge 永久刪除預定刪除時間不晚於 now 的帳號和它的資料。
// 單一帳號失敗時記 log 並繼續處理其他帳號，最後把所有錯誤合併回傳。
// 同一批的兩個帳號之間停頓 pause，避免背景刪除占滿資料庫。
// ctx 被取消或逾時時停止，回傳的錯誤包含 ctx.Err()。
func (s *Service) Purge(ctx context.Context, now time.Time) (PurgeResult, error) {
	var res PurgeResult
	var errs []error
	// 游標往後走，刪除失敗的帳號這次不會再被取出，也不會擋住後面的帳號。
	after := uuid.Nil
	for {
		ids, err := s.auth.UsersDueForDeletion(ctx, now, after, purgeBatchSize)
		if err != nil {
			return res, errors.Join(append(errs, err)...)
		}
		for i, id := range ids {
			// context 結束後剩下的帳號都會失敗，直接停止。
			if err := ctx.Err(); err != nil {
				return res, errors.Join(append(errs, err)...)
			}
			ok, err := s.auth.PurgeIfDue(ctx, id, now, func(ctx context.Context, tx bun.Tx) error {
				return s.deleteUserData(ctx, tx, id)
			})
			// ok 而且 err 不是 nil：帳號已刪除，但撤銷 session 失敗。
			if ok {
				res.Purged++
				slog.InfoContext(ctx, "account purged", "user_id", id)
			}
			if err != nil {
				if !ok {
					res.Failed++
				}
				slog.ErrorContext(ctx, "purge account", "user_id", id, "deleted", ok, "error", err)
				errs = append(errs, fmt.Errorf("account: purge %s: %w", id, err))
			}
			if s.pause > 0 && i < len(ids)-1 {
				if err := s.sleep(ctx, s.pause); err != nil {
					return res, errors.Join(append(errs, err)...)
				}
			}
		}
		if len(ids) < purgeBatchSize {
			return res, errors.Join(errs...)
		}
		after = ids[len(ids)-1]
	}
}
