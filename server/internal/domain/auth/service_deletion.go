package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

// DeletionGracePeriod 是申請刪除到永久刪除之間保留帳號的時間。
const DeletionGracePeriod = 14 * 24 * time.Hour

// 申請、取消和到期刪除都要同時改 auth 和其他領域的資料。三者都先鎖住 users 那一列，才呼叫傳入的函式，
// 所以改到同一個使用者的流程鎖的順序一致，不會互相等待。Redis 的 session 在交易提交之後才處理。

// RequestDeletion 比對目前登入使用者的密碼，把帳號標記為刪除中並撤銷全部 session，回傳預定刪除時間。
// 密碼嘗試次數和 Login 共用。已經是刪除中時維持原本的時間。
// 提交之後撤銷 session 失敗時回傳錯誤，這時帳號已經是刪除中；使用者重試是安全的，時間不變，session 會再撤銷一次。
//
// hide 在交易裡、鎖住使用者並寫入刪除欄位之後、提交之前呼叫，收到的 tx 就是這個交易。
// hide 回傳錯誤時整個交易回滾，錯誤原樣回傳。
func (s *Service) RequestDeletion(ctx context.Context, password string, hide func(ctx context.Context, tx bun.Tx, userID uuid.UUID) error) (time.Time, error) {
	u, err := s.Me(ctx)
	if err != nil {
		return time.Time{}, err
	}
	if err := s.checkDeletionPassword(ctx, u, password); err != nil {
		return time.Time{}, err
	}

	var scheduled time.Time
	err = s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		locked, err := st.lockUserByID(ctx, u.ID)
		if errors.Is(err, errUserNotFound) {
			return ErrUnauthenticated
		}
		if err != nil {
			return err
		}
		if locked.DeletionScheduledAt == nil {
			now := time.Now().UTC().Truncate(time.Microsecond)
			due := now.Add(DeletionGracePeriod)
			locked.DeletionRequestedAt, locked.DeletionScheduledAt, locked.UpdatedAt = &now, &due, now
			if err := st.updateDeletion(ctx, locked); err != nil {
				return err
			}
		}
		scheduled = *locked.DeletionScheduledAt
		return hide(ctx, tx, locked.ID)
	})
	if err != nil {
		return time.Time{}, err
	}
	// 刪除已經提交，請求中斷也要撤銷完。
	if err := s.revokeAllSessions(context.WithoutCancel(ctx), u.ID); err != nil {
		return time.Time{}, err
	}
	return scheduled, nil
}

// CancelDeletion 用 Login 給的取消憑證取消刪除並登入。憑證只能用一次。
// 憑證有效但帳號已經不是刪除中時一樣登入；憑證無效或帳號已刪除時回傳 ErrInvalidCancelToken。
//
// unhide 在交易裡、鎖住使用者並清掉刪除欄位之後、提交之前呼叫，收到的 tx 就是這個交易。
// unhide 回傳錯誤時整個交易回滾，錯誤原樣回傳，不建立 session；憑證已經作廢，要重新登入取得新的。
func (s *Service) CancelDeletion(ctx context.Context, cancelToken string, unhide func(ctx context.Context, tx bun.Tx, userID uuid.UUID) error) (*AuthResult, error) {
	userID, err := s.consumeCancelToken(ctx, cancelToken)
	if err != nil {
		return nil, err
	}

	var u *User
	err = s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		var err error
		u, err = st.lockUserByID(ctx, userID)
		if errors.Is(err, errUserNotFound) {
			return ErrInvalidCancelToken
		}
		if err != nil {
			return err
		}
		if u.DeletionScheduledAt != nil {
			u.DeletionRequestedAt, u.DeletionScheduledAt = nil, nil
			u.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
			if err := st.updateDeletion(ctx, u); err != nil {
				return err
			}
		}
		return unhide(ctx, tx, userID)
	})
	if err != nil {
		return nil, err
	}
	return s.newAuthResult(ctx, u)
}

// LockDeletionState 在 tx 裡鎖住使用者那一列直到交易結束，回傳帳號是不是刪除中。
// 給其他領域在寫入前確認帳號狀態用。
// 鎖的順序和刪除流程一致：要先呼叫它，才能取得呼叫方自己的鎖。
// 寫入設計師的資料前，優先用 designer.LockActiveDesigner，它已經處理好順序。
// 使用者不存在時回傳 ErrUnauthenticated。
func (s *Service) LockDeletionState(ctx context.Context, tx bun.Tx, userID uuid.UUID) (pendingDeletion bool, err error) {
	u, err := s.store.withTx(tx).lockUserByID(ctx, userID)
	if errors.Is(err, errUserNotFound) {
		return false, ErrUnauthenticated
	}
	if err != nil {
		return false, err
	}
	return u.DeletionScheduledAt != nil, nil
}

// UsersDueForDeletion 回傳預定刪除時間不晚於 now 的使用者 id，依 id 排序，最多 limit 筆。
// 只回傳大於 after 的 id：第一批傳 uuid.Nil，之後傳上一批的最後一個。limit 需要大於 0。
func (s *Service) UsersDueForDeletion(ctx context.Context, now time.Time, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	// bun 把 limit <= 0 當成不限筆數。
	if limit <= 0 {
		return nil, fmt.Errorf("auth: limit must be positive, got %d", limit)
	}
	return s.store.userIDsDueForDeletion(ctx, now, after, limit)
}

// PurgeIfDue 在使用者仍然到期時永久刪除帳號並撤銷全部 session，回傳 true。
// 使用者不存在、不是刪除中（例如剛取消）或還沒到期時回傳 false。
// 回傳 true 和錯誤表示帳號已刪除，但撤銷 session 失敗。
//
// deleteData 在交易裡、鎖住使用者並確認到期之後、刪除 users 那一列之前呼叫，收到的 tx 就是這個交易，
// 讓呼叫的人刪除其他領域的資料。deleteData 回傳錯誤時整個交易回滾，錯誤原樣回傳。
func (s *Service) PurgeIfDue(ctx context.Context, userID uuid.UUID, now time.Time, deleteData func(ctx context.Context, tx bun.Tx) error) (bool, error) {
	purged := false
	err := s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		u, err := st.lockUserByID(ctx, userID)
		if errors.Is(err, errUserNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if u.DeletionScheduledAt == nil || u.DeletionScheduledAt.After(now) {
			return nil
		}
		if err := deleteData(ctx, tx); err != nil {
			return err
		}
		if err := st.deleteUser(ctx, userID); err != nil {
			return err
		}
		purged = true
		return nil
	})
	if err != nil {
		return false, err
	}
	if !purged {
		return false, nil
	}
	return true, s.revokeAllSessions(context.WithoutCancel(ctx), userID)
}

// checkDeletionPassword 用和 Login 相同的計數限制比對密碼，正確時歸零，錯誤時回傳 ErrInvalidPassword。
func (s *Service) checkDeletionPassword(ctx context.Context, u *User, password string) error {
	attempts, err := s.cache.recordLoginFailure(ctx, u.Email)
	if err != nil {
		return err
	}
	if attempts > maxLoginFailures {
		return ErrTooManyAttempts
	}
	ok, err := verifyPassword(password, u.PasswordHash)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidPassword
	}
	return s.cache.clearLoginFailures(ctx, u.Email)
}

// createCancelToken 建立取消憑證。Redis 只存它的雜湊，資料外洩也拿不到可用的憑證。
func (s *Service) createCancelToken(ctx context.Context, userID uuid.UUID) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	if err := s.cache.saveCancelToken(ctx, cancelTokenHash(token), userID); err != nil {
		return "", err
	}
	return token, nil
}

// consumeCancelToken 一次取出並作廢憑證，回傳它的 user id。
func (s *Service) consumeCancelToken(ctx context.Context, token string) (uuid.UUID, error) {
	userID, found, err := s.cache.takeCancelToken(ctx, cancelTokenHash(token))
	if err != nil {
		return uuid.Nil, err
	}
	if !found {
		return uuid.Nil, ErrInvalidCancelToken
	}
	return userID, nil
}

func cancelTokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
