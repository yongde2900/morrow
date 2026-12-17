// Package db 提供 Postgres 連線與交易。store 的查詢一律由呼叫者傳入連線池（Bun）或交易（RunInTx 的 tx）。
package db

import (
	"context"
	"fmt"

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
