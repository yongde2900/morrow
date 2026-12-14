package account

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/apperr"
	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/domain/work"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	"github.com/yongde2900/morrow/server/internal/platform/logtest"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
	"github.com/yongde2900/morrow/server/internal/platform/redis/redistest"
	"github.com/yongde2900/morrow/server/internal/platform/river"
)

const testEmail, testPassword = "amy@example.com", "correct-horse"

type fixture struct {
	db       *db.DB
	auth     *auth.Service
	designer *designer.Service
	video    *fakeVideo
	account  *Service
}

func newFixture(t *testing.T, client *redis.Client) fixture {
	t.Helper()
	d := dbtest.New(t)
	a := auth.NewService(d, client)
	ds := designer.NewService(d, a)
	inserter, err := river.NewInserter(d)
	if err != nil {
		t.Fatal(err)
	}
	video := &fakeVideo{}
	return fixture{db: d, auth: a, designer: ds, video: video, account: NewService(a, ds, work.NewService(d, ds, video, inserter), 0)}
}

func (f fixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := f.db.Bun().ExecContext(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.Bun().QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f fixture) register(t *testing.T, email string) *auth.AuthResult {
	t.Helper()
	res, err := f.auth.Register(context.Background(), email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// insertUsers 直接寫入 n 個使用者，省去註冊時雜湊密碼的時間。
func (f fixture) insertUsers(t *testing.T, n int, scheduled time.Time) []uuid.UUID {
	t.Helper()
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = uuid.New()
		f.exec(t, "INSERT INTO users (id, email, password_hash) VALUES (?, ?, 'x')", ids[i], fmt.Sprintf("%s@example.com", ids[i]))
		f.setPending(t, ids[i], scheduled)
	}
	return ids
}

func (f fixture) setPending(t *testing.T, id uuid.UUID, scheduled time.Time) {
	t.Helper()
	f.exec(t, "UPDATE users SET deletion_requested_at = ?, deletion_scheduled_at = ? WHERE id = ?",
		scheduled.Add(-auth.DeletionGracePeriod), scheduled, id)
}

// becomeDesigner 讓使用者有一筆已核准的申請和設計師身分。
func (f fixture) becomeDesigner(t *testing.T, id uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	a, err := f.designer.Apply(ctx, id, designer.ApplicationInput{
		DisplayName: "Amy", ShopName: "Amy Hair", Instagram: "amy.hair", Skills: designer.AllSkills[:1],
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.designer.Approve(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
}

// blockPurge 讓 designer.DeleteUserData 因外鍵失敗。每個使用者要先是設計師。
func (f fixture) blockPurge(t *testing.T, ids ...uuid.UUID) {
	t.Helper()
	f.exec(t, "CREATE TABLE purge_blocker (user_id uuid REFERENCES designers (user_id))")
	for _, id := range ids {
		f.exec(t, "INSERT INTO purge_blocker (user_id) VALUES (?)", id)
	}
}

func (f fixture) assertGone(t *testing.T, id uuid.UUID) {
	t.Helper()
	for _, table := range []string{"users WHERE id", "designers WHERE user_id", "designer_applications WHERE user_id"} {
		if n := f.count(t, "SELECT count(*) FROM "+table+" = ?", id); n != 0 {
			t.Errorf("%s = deleted user: %d rows, want 0", table, n)
		}
	}
}

func (f fixture) assertKept(t *testing.T, id uuid.UUID) {
	t.Helper()
	for _, table := range []string{"users WHERE id", "designers WHERE user_id", "designer_applications WHERE user_id"} {
		if n := f.count(t, "SELECT count(*) FROM "+table+" = ?", id); n != 1 {
			t.Errorf("%s = kept user: %d rows, want 1", table, n)
		}
	}
}

// assertPurgedLog 檢查 id 有一筆刪除成功的 log，而且 log 裡沒有 email。
func assertPurgedLog(t *testing.T, output, id string) {
	t.Helper()
	if want := `level=INFO msg="account purged" user_id=` + id; strings.Count(output, want) != 1 {
		t.Errorf("log = %q, want one %q", output, want)
	}
	if strings.Contains(output, "@") {
		t.Errorf("log = %q, want no email", output)
	}
}

// purge 執行 Purge；迴圈停不下來時逾時並讓測試失敗。
func (f fixture) purge(t *testing.T) (PurgeResult, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := f.account.Purge(ctx, time.Now())
	if ctx.Err() != nil {
		t.Fatalf("Purge() did not finish: %+v, %v", res, ctx.Err())
	}
	return res, err
}

func TestPurgeDeletesDueUser(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	log := logtest.Capture(t)
	ctx := context.Background()
	reg := f.register(t, testEmail)
	f.becomeDesigner(t, reg.User.ID)
	f.setPending(t, reg.User.ID, time.Now().Add(-time.Hour))

	if res, err := f.purge(t); res.Purged != 1 || err != nil {
		t.Fatalf("Purge() = %+v, %v; want 1, nil", res, err)
	}
	f.assertGone(t, reg.User.ID)
	assertPurgedLog(t, log.String(), reg.User.ID.String())
	if _, err := f.auth.Authenticate(ctx, reg.Token); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("Authenticate() error = %v, want ErrUnauthenticated", err)
	}
	f.register(t, testEmail)
}

func TestPurgeKeepsNotDueAndCancelledUsers(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	ctx := context.Background()

	notDue := f.register(t, "notdue@example.com")
	f.becomeDesigner(t, notDue.User.ID)
	f.setPending(t, notDue.User.ID, time.Now().Add(time.Hour))

	cancelled := f.register(t, testEmail)
	f.becomeDesigner(t, cancelled.User.ID)
	f.setPending(t, cancelled.User.ID, time.Now().Add(-time.Hour))
	_, err := f.auth.Login(ctx, testEmail, testPassword)
	cancelToken := cancelTokenFrom(t, err)
	if _, err := f.account.CancelDeletion(ctx, cancelToken); err != nil {
		t.Fatal(err)
	}

	if res, err := f.purge(t); res.Purged != 0 || err != nil {
		t.Fatalf("Purge() = %+v, %v; want 0, nil", res, err)
	}
	f.assertKept(t, notDue.User.ID)
	f.assertKept(t, cancelled.User.ID)
}

func TestPurgeDeletesMoreThanOneBatch(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	f.insertUsers(t, 101, time.Now().Add(-time.Hour))

	if res, err := f.purge(t); res.Purged != 101 || err != nil {
		t.Fatalf("Purge() = %+v, %v; want 101, nil", res, err)
	}
	if n := f.count(t, "SELECT count(*) FROM users"); n != 0 {
		t.Fatalf("users left = %d, want 0", n)
	}
}

func TestPurgeContinuesAfterOneUserFails(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	log := logtest.Capture(t)
	var ids []uuid.UUID
	// 依 id 排序，先註冊的 ids[0] 最先處理；它失敗後仍要繼續刪後面兩個。
	for i := range 3 {
		reg := f.register(t, fmt.Sprintf("user%d@example.com", i))
		f.becomeDesigner(t, reg.User.ID)
		f.setPending(t, reg.User.ID, time.Now().Add(time.Duration(i-10)*time.Hour))
		ids = append(ids, reg.User.ID)
	}
	f.blockPurge(t, ids[0])

	res, err := f.purge(t)
	if res != (PurgeResult{Purged: 2, Failed: 1}) || err == nil {
		t.Fatalf("Purge() = %+v, %v; want 2 purged, 1 failed and an error", res, err)
	}
	f.assertKept(t, ids[0])
	f.assertGone(t, ids[1])
	f.assertGone(t, ids[2])
	if !strings.Contains(log.String(), "level=ERROR") || !strings.Contains(log.String(), ids[0].String()) {
		t.Errorf("log = %q, want an error with the failed user id", log.String())
	}
}

func TestPurgeStopsWhenTheOnlyDueUserKeepsFailing(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	logtest.Capture(t)
	reg := f.register(t, testEmail)
	f.becomeDesigner(t, reg.User.ID)
	f.setPending(t, reg.User.ID, time.Now().Add(-time.Hour))
	f.blockPurge(t, reg.User.ID)

	if res, err := f.purge(t); res.Purged != 0 || err == nil {
		t.Fatalf("Purge() = %+v, %v; want 0 and an error", res, err)
	}
	f.assertKept(t, reg.User.ID)
}

// 持續失敗的使用者超過一批時，排在後面的帳號仍要刪得到。
func TestPurgeIsNotBlockedByMoreThanABatchOfFailingUsers(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	log := logtest.Capture(t)
	due := time.Now().Add(-time.Hour)
	failing := f.insertUsers(t, 101, due)
	for _, id := range failing {
		application := uuid.New()
		f.exec(t, `INSERT INTO designer_applications (id, user_id, status, display_name, shop_name, instagram, skills, reviewed_at)
			VALUES (?, ?, 'approved', 'Amy', 'Amy Hair', 'amy', '{hair}', now())`, application, id)
		f.exec(t, "INSERT INTO designers (user_id, application_id, display_name, skills) VALUES (?, ?, 'Amy', '{hair}')", id, application)
	}
	f.blockPurge(t, failing...)
	// 正常的使用者 id 最大、到期時間最晚，怎麼排都在失敗的使用者後面。
	healthy := uuid.Max
	f.exec(t, "INSERT INTO users (id, email, password_hash) VALUES (?, 'healthy@example.com', 'x')", healthy)
	f.setPending(t, healthy, due.Add(time.Minute))

	res, err := f.purge(t)
	if res.Purged != 1 || err == nil {
		t.Fatalf("Purge() = %+v, %v; want 1 and an error", res, err)
	}
	f.assertGone(t, healthy)
	for _, id := range failing {
		if got := strings.Count(err.Error(), "account: purge "+id.String()); got != 1 {
			t.Fatalf("user %s appears %d times in the error, want 1", id, got)
		}
	}
	if got := strings.Count(log.String(), "level=ERROR"); got != len(failing) {
		t.Errorf("logged errors = %d, want %d", got, len(failing))
	}
}

// cancelOnLog 在第一次寫 log 時取消 context，讓取消發生在一批的中途。
type cancelOnLog struct {
	bytes.Buffer
	cancel context.CancelFunc
}

func (w *cancelOnLog) Write(p []byte) (int, error) {
	w.cancel()
	return w.Buffer.Write(p)
}

func TestPurgeStopsWhenContextIsCancelled(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	var ids []uuid.UUID
	for i := range 3 {
		reg := f.register(t, fmt.Sprintf("user%d@example.com", i))
		f.becomeDesigner(t, reg.User.ID)
		f.setPending(t, reg.User.ID, time.Now().Add(-time.Hour))
		ids = append(ids, reg.User.ID)
	}
	f.blockPurge(t, ids...)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := &cancelOnLog{cancel: cancel}
	logtest.CaptureTo(t, out)

	res, err := f.account.Purge(ctx, time.Now())
	if res != (PurgeResult{Failed: 1}) || !errors.Is(err, context.Canceled) {
		t.Fatalf("Purge() = %+v, %v; want 0 purged, 1 failed and context.Canceled", res, err)
	}
	if got := strings.Count(out.String(), "level=ERROR"); got != 1 {
		t.Errorf("logged errors = %d, want 1", got)
	}
}

// 帳號已刪除、但撤銷 session 失敗時仍算成已刪除。
func TestPurgeCountsUserWhenRevokingSessionsFails(t *testing.T) {
	url := cmp.Or(os.Getenv("TEST_REDIS_URL"), "redis://localhost:6379/0")
	// 到期刪除只有撤銷 session 用到 Redis，關掉連線讓它失敗。這個客戶端沒有寫入任何 key。
	client, err := redis.OpenWithPrefix(context.Background(), url, "test:"+rand.Text()+":")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	f := newFixture(t, client)
	log := logtest.Capture(t)
	id := f.insertUsers(t, 1, time.Now().Add(-time.Hour))[0]

	res, err := f.purge(t)
	if res != (PurgeResult{Purged: 1}) || err == nil {
		t.Fatalf("Purge() = %+v, %v; want 1 purged, 0 failed and an error", res, err)
	}
	f.assertGone(t, id)
	assertPurgedLog(t, log.String(), id.String())
	if !strings.Contains(log.String(), "level=ERROR") {
		t.Errorf("log = %q, want an error", log.String())
	}
}

// recordPauses 換掉等待函式，記下每次停頓的長度而不真的等。
func (f fixture) recordPauses(pause time.Duration) *[]time.Duration {
	var pauses []time.Duration
	f.account.pause = pause
	f.account.sleep = func(_ context.Context, d time.Duration) error {
		pauses = append(pauses, d)
		return nil
	}
	return &pauses
}

// 失敗的帳號之後也要停頓，最後一個帳號之後不停。
func TestPurgePausesBetweenAccounts(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	logtest.Capture(t)
	ids := f.insertUsers(t, 2, time.Now().Add(-time.Hour))
	reg := f.register(t, testEmail)
	f.becomeDesigner(t, reg.User.ID)
	f.setPending(t, reg.User.ID, time.Now().Add(-time.Hour))
	f.blockPurge(t, reg.User.ID)
	pauses := f.recordPauses(50 * time.Millisecond)

	if res, err := f.purge(t); res.Purged != len(ids) || err == nil {
		t.Fatalf("Purge() = %+v, %v; want %d and an error", res, err, len(ids))
	}
	if want := []time.Duration{50 * time.Millisecond, 50 * time.Millisecond}; !slices.Equal(*pauses, want) {
		t.Fatalf("pauses = %v, want %v", *pauses, want)
	}
}

// 每批的最後一個帳號之後不停：101 個帳號分成 100 和 1，停 99 次。
func TestPurgeDoesNotPauseAfterTheLastAccountOfABatch(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	f.insertUsers(t, 101, time.Now().Add(-time.Hour))
	pauses := f.recordPauses(time.Millisecond)

	if res, err := f.purge(t); res.Purged != 101 || err != nil {
		t.Fatalf("Purge() = %+v, %v; want 101, nil", res, err)
	}
	if got := len(*pauses); got != 99 {
		t.Fatalf("pauses = %d, want 99", got)
	}
}

func TestPurgeWaitsForThePause(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	f.insertUsers(t, 3, time.Now().Add(-time.Hour))
	f.account.pause = 50 * time.Millisecond

	start := time.Now()
	if res, err := f.purge(t); res.Purged != 3 || err != nil {
		t.Fatalf("Purge() = %+v, %v; want 3, nil", res, err)
	}
	if elapsed := time.Since(start); elapsed < 100*time.Millisecond {
		t.Fatalf("Purge() took %v, want at least 100ms", elapsed)
	}
}

func TestPurgeStopsWhenContextIsCancelledDuringThePause(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	f.insertUsers(t, 3, time.Now().Add(-time.Hour))
	f.account.pause = time.Hour

	// 逾時讓停不下來的等待不會卡住測試。
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx, cancelPurge := context.WithCancel(ctx)
	defer cancelPurge()
	// 第一個帳號刪掉後，Purge 就在停頓中。
	go func() {
		for ctx.Err() == nil {
			var left int
			err := f.db.Bun().QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&left)
			if err == nil && left < 3 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond)
		cancelPurge()
	}()

	res, err := f.account.Purge(ctx, time.Now())
	if res.Purged != 1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("Purge() = %+v, %v; want 1 and context.Canceled", res, err)
	}
	if left := f.count(t, "SELECT count(*) FROM users"); left != 2 {
		t.Fatalf("users left = %d, want 2", left)
	}
}

func TestRequestAndCancelDeletion(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	ctx := context.Background()
	reg := f.register(t, testEmail)

	scheduled, err := f.account.RequestDeletion(auth.WithSession(ctx, reg.User.ID, reg.Token), testPassword)
	if err != nil || time.Until(scheduled) < auth.DeletionGracePeriod-time.Minute {
		t.Fatalf("RequestDeletion() = %v, %v; want about 14 days later", scheduled, err)
	}
	_, err = f.auth.Login(ctx, testEmail, testPassword)
	cancelToken := cancelTokenFrom(t, err)

	res, err := f.account.CancelDeletion(ctx, cancelToken)
	if err != nil {
		t.Fatalf("CancelDeletion() error = %v", err)
	}
	if _, err := f.auth.Authenticate(ctx, res.Token); err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	n := f.count(t, "SELECT count(*) FROM users WHERE id = ? AND deletion_requested_at IS NULL AND deletion_scheduled_at IS NULL", reg.User.ID)
	if n != 1 {
		t.Fatal("deletion columns not cleared")
	}
}

func TestPurgeArgsKind(t *testing.T) {
	if got := (PurgeArgs{}).Kind(); got != "account_purge" {
		t.Fatalf("Kind() = %q, want account_purge", got)
	}
}

// 定期工作每天會再排一次，失敗的工作不需要 River 預設的 25 次重試。
func TestPurgeArgsLimitsAttempts(t *testing.T) {
	if got := (PurgeArgs{}).InsertOpts().MaxAttempts; got != 3 {
		t.Fatalf("InsertOpts().MaxAttempts = %d, want 3", got)
	}
}

func TestDeletionHidesDesignerAndCancellingUnhides(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	ctx := context.Background()
	reg := f.register(t, testEmail)
	f.becomeDesigner(t, reg.User.ID)
	const hiddenRows = "SELECT count(*) FROM designers WHERE user_id = ? AND hidden_at IS NOT NULL"

	if _, err := f.account.RequestDeletion(auth.WithSession(ctx, reg.User.ID, reg.Token), testPassword); err != nil {
		t.Fatalf("RequestDeletion() error = %v", err)
	}
	if n := f.count(t, hiddenRows, reg.User.ID); n != 1 {
		t.Fatalf("hidden designers after RequestDeletion = %d, want 1", n)
	}

	_, err := f.auth.Login(ctx, testEmail, testPassword)
	if _, err := f.account.CancelDeletion(ctx, cancelTokenFrom(t, err)); err != nil {
		t.Fatalf("CancelDeletion() error = %v", err)
	}
	if n := f.count(t, hiddenRows, reg.User.ID); n != 0 {
		t.Fatalf("hidden designers after CancelDeletion = %d, want 0", n)
	}
}

// 申請中就申請刪除、之後才核准：設計師頁要隱藏，取消刪除後才出現。
func TestApprovingDuringDeletionHidesDesignerUntilCancelled(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	ctx := context.Background()
	reg := f.register(t, testEmail)
	a, err := f.designer.Apply(ctx, reg.User.ID, designer.ApplicationInput{
		DisplayName: "Amy", ShopName: "Amy Hair", Instagram: "amy.hair", Skills: designer.AllSkills[:1],
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.account.RequestDeletion(auth.WithSession(ctx, reg.User.ID, reg.Token), testPassword); err != nil {
		t.Fatalf("RequestDeletion() error = %v", err)
	}

	if _, err := f.designer.Approve(ctx, a.ID); err != nil {
		t.Fatalf("Approve() error = %v", err)
	}
	if _, err := f.designer.Profile(ctx, reg.User.ID); !errors.Is(err, designer.ErrDesignerNotFound) {
		t.Fatalf("Profile() during deletion error = %v, want ErrDesignerNotFound", err)
	}

	_, err = f.auth.Login(ctx, testEmail, testPassword)
	if _, err := f.account.CancelDeletion(ctx, cancelTokenFrom(t, err)); err != nil {
		t.Fatalf("CancelDeletion() error = %v", err)
	}
	if _, err := f.designer.Profile(ctx, reg.User.ID); err != nil {
		t.Fatalf("Profile() after cancelling error = %v", err)
	}
}

// addWork 讓設計師有一支已發布的作品，回傳作品 id。
func (f fixture) addWork(t *testing.T, designerID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	f.exec(t, `INSERT INTO works (id, designer_id, video_id, status, cover_time_ms, published_at)
		VALUES (?, ?, ?, 'published', 0, now())`, id, designerID, "v-"+id.String())
	f.exec(t, `INSERT INTO style_tags (id, category_id, name) VALUES (?, 'hair', ?) ON CONFLICT DO NOTHING`, uuid.New(), "bob")
	f.exec(t, `INSERT INTO work_style_tags (work_id, tag_id, position)
		SELECT ?, id, 0 FROM style_tags WHERE category_id = 'hair' AND name = 'bob'`, id)
	return id
}

func TestDeletionHidesWorksAndCancellingUnhides(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	ctx := context.Background()
	reg := f.register(t, testEmail)
	f.becomeDesigner(t, reg.User.ID)
	f.addWork(t, reg.User.ID)
	const hiddenRows = "SELECT count(*) FROM works WHERE designer_id = ? AND owner_hidden_at IS NOT NULL"

	if _, err := f.account.RequestDeletion(auth.WithSession(ctx, reg.User.ID, reg.Token), testPassword); err != nil {
		t.Fatalf("RequestDeletion() error = %v", err)
	}
	if n := f.count(t, hiddenRows, reg.User.ID); n != 1 {
		t.Fatalf("hidden works after RequestDeletion = %d, want 1", n)
	}

	_, err := f.auth.Login(ctx, testEmail, testPassword)
	if _, err := f.account.CancelDeletion(ctx, cancelTokenFrom(t, err)); err != nil {
		t.Fatalf("CancelDeletion() error = %v", err)
	}
	if n := f.count(t, hiddenRows, reg.User.ID); n != 0 {
		t.Fatalf("hidden works after CancelDeletion = %d, want 0", n)
	}
}

// 隱藏作品和帳號狀態在同一個交易：隱藏失敗時帳號不會進入刪除中。
func TestRequestDeletionRollsBackWhenHidingWorksFails(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	ctx := context.Background()
	reg := f.register(t, testEmail)
	f.becomeDesigner(t, reg.User.ID)
	f.addWork(t, reg.User.ID)
	f.exec(t, `CREATE FUNCTION fail_work_update() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'boom'; END $$`)
	f.exec(t, "CREATE TRIGGER fail_work_update BEFORE UPDATE ON works FOR EACH ROW EXECUTE FUNCTION fail_work_update()")

	if _, err := f.account.RequestDeletion(auth.WithSession(ctx, reg.User.ID, reg.Token), testPassword); err == nil {
		t.Fatal("RequestDeletion() error = nil, want an error")
	}
	if n := f.count(t, "SELECT count(*) FROM users WHERE id = ? AND deletion_requested_at IS NOT NULL", reg.User.ID); n != 0 {
		t.Fatal("account entered deletion although hiding works failed")
	}
	if n := f.count(t, "SELECT count(*) FROM designers WHERE user_id = ? AND hidden_at IS NOT NULL", reg.User.ID); n != 0 {
		t.Fatal("designer stayed hidden although the transaction failed")
	}
}

func TestPurgeDeletesWorksOfDueDesigner(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	reg := f.register(t, testEmail)
	f.becomeDesigner(t, reg.User.ID)
	workID := f.addWork(t, reg.User.ID)
	f.setPending(t, reg.User.ID, time.Now().Add(-time.Hour))

	if res, err := f.purge(t); res.Purged != 1 || err != nil {
		t.Fatalf("Purge() = %+v, %v; want 1, nil", res, err)
	}
	f.assertGone(t, reg.User.ID)
	if n := f.count(t, "SELECT count(*) FROM works WHERE designer_id = ?", reg.User.ID); n != 0 {
		t.Errorf("works left = %d, want 0", n)
	}
	if n := f.count(t, "SELECT count(*) FROM work_style_tags WHERE work_id = ?", workID); n != 0 {
		t.Errorf("work_style_tags left = %d, want 0", n)
	}
	if want := []string{"v-" + workID.String()}; !slices.Equal(f.video.deleted, want) {
		t.Errorf("deleted videos = %v, want %v", f.video.deleted, want)
	}
}

func TestPurgeKeepsAccountWhenVideoDeleteFails(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	logtest.Capture(t)
	reg := f.register(t, testEmail)
	f.becomeDesigner(t, reg.User.ID)
	f.addWork(t, reg.User.ID)
	f.setPending(t, reg.User.ID, time.Now().Add(-time.Hour))
	f.video.deleteErr = errors.New("cloudflare down")

	res, err := f.purge(t)
	if res != (PurgeResult{Failed: 1}) || err == nil {
		t.Fatalf("Purge() = %+v, %v; want 1 failed and an error", res, err)
	}
	f.assertKept(t, reg.User.ID)
	if n := f.count(t, "SELECT count(*) FROM works WHERE designer_id = ?", reg.User.ID); n != 1 {
		t.Errorf("works = %d, want 1", n)
	}
}

// cancelTokenFrom 從登入刪除中帳號的錯誤取出取消憑證。
func cancelTokenFrom(t *testing.T, err error) string {
	t.Helper()
	var appErr *apperr.Error
	if !errors.Is(err, auth.ErrAccountPendingDeletion) || !errors.As(err, &appErr) {
		t.Fatalf("Login() error = %v, want ErrAccountPendingDeletion", err)
	}
	token, _ := appErr.Extensions["deletionCancelToken"].(string)
	return token
}
