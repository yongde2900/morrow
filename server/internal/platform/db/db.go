// Package db 提供 Postgres 連線與交易。store 的查詢一律由呼叫者傳入連線池（Bun）或交易（RunInTx 的 tx）。
package db

import (
	"context"
	"database/sql/driver"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

// DB 包裝 pgx 連線池和使用同一個池的 bun。
type DB struct {
	pool *pgxpool.Pool
	bun  *bun.DB
}

// Open 建立 pgx 連線池，bun 透過 database/sql 使用同一個池。回傳前會 ping 一次。
func Open(ctx context.Context, url string) (*DB, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("db: open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	return &DB{
		pool: pool,
		bun:  bun.NewDB(stdlib.OpenDBFromPool(pool), pgdialect.New()),
	}, nil
}

// Close 關閉連線池，會等到所有借出的連線歸還。
func (d *DB) Close() {
	_ = d.bun.Close()
	d.pool.Close()
}

// Pool 回傳底層的 pgx 連線池，給 River 這類直接使用 pgx 的套件使用。
func (d *DB) Pool() *pgxpool.Pool {
	return d.pool
}

// Bun 回傳底層的 *bun.DB，也就是不在交易裡的查詢用的連線池。
func (d *DB) Bun() *bun.DB {
	return d.bun
}

func (d *DB) RunInTx(ctx context.Context, fn func(ctx context.Context, tx bun.Tx) error) error {
	return d.bun.RunInTx(ctx, nil, fn)
}

// unlockTimeout 是解鎖最多等多久；超過就關掉連線，由 Postgres 放掉鎖。
const unlockTimeout = 5 * time.Second

// WithLock 在一條專用連線上拿 key 的 session advisory lock，執行 fn，結束後解鎖並歸還連線。
// fn 收到持鎖的連線 conn，查詢都要用它：另外向連線池借連線時，池用完會讓拿到鎖的呼叫全部等不到連線。
// fn 不在交易裡，可以呼叫外部服務。同一個 key 的 WithLock 依序執行；不同的 key 雜湊後相同時也會依序執行，只是比較慢。
// 等鎖時 ctx 結束就回傳包住 ctx 錯誤的錯誤，fn 不會執行。
// 同一個 key 巢狀呼叫 WithLock 會卡死（兩條不同的連線）。
func (d *DB) WithLock(ctx context.Context, key string, fn func(ctx context.Context, conn bun.IDB) error) error {
	conn, err := d.bun.Conn(ctx)
	if err != nil {
		return fmt.Errorf("db: acquire lock connection: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock(hashtextextended(?, 0))", key); err != nil {
		// 加鎖可能在逾時的同時成功；丟掉連線讓 Postgres 放掉可能拿到的鎖。
		// pgx 預設在 ctx 結束時已經會關掉連線，這裡防的是換了 ContextWatcherHandler 的情況。
		discard(conn)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return fmt.Errorf("db: lock %q: %w", key, err)
	}
	defer func() {
		// ctx 結束了也要解鎖；解鎖失敗就丟掉連線，不讓鎖跟著連線回到池裡。
		uctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), unlockTimeout)
		defer cancel()
		if _, err := conn.ExecContext(uctx, "SELECT pg_advisory_unlock(hashtextextended(?, 0))", key); err != nil {
			discard(conn)
		}
	}()
	return fn(ctx, conn)
}

// discard 關掉 conn 底層的 pgx 連線，連線斷開後 Postgres 會放掉它持有的鎖。
// database/sql 收到 driver.ErrBadConn 時只會把連線還給 pgxpool、不會關掉，所以要先關掉 *pgx.Conn；pgxpool 會丟掉已關閉的連線。
// driver 回傳 ErrBadConn 時 database/sql 已經先關掉 sql.Conn，Raw 不會執行；那時 pgx 連線不是已經關了，就是查詢沒送出：加鎖沒送出就沒拿到鎖；解鎖用的是不會被取消的新 ctx，不會沒送出。
func discard(conn bun.Conn) {
	_ = conn.Raw(func(dc any) error {
		if c, ok := dc.(*stdlib.Conn); ok {
			ctx, cancel := context.WithTimeout(context.Background(), unlockTimeout)
			defer cancel()
			_ = c.Conn().Close(ctx)
		}
		return driver.ErrBadConn
	})
}
