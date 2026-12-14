package db

import (
	"context"
	"database/sql"

	"github.com/uptrace/bun"
)

type txKey struct{}

// Conn 回傳目前 context 裡的交易；沒有交易時回傳連線池。store 一律用它執行查詢。
func (d *DB) Conn(ctx context.Context) bun.IDB {
	if tx, ok := ctx.Value(txKey{}).(bun.Tx); ok {
		return tx
	}
	return d.bun
}

// RunInTx 在交易裡執行 fn，fn 拿到的 ctx 帶著這個交易。
// fn 回傳 nil 就 commit；回傳錯誤或 panic 就 rollback（panic 會繼續往上拋）。
// ctx 裡已經有交易時，直接在同一個交易裡執行 fn，由最外層決定 commit 或 rollback。
// 巢狀呼叫沒有 savepoint：內層回傳錯誤、但外層吞掉錯誤並回傳 nil 時，內層寫入的資料仍會 commit。
// 帶著交易的 ctx 不能同時給多個 goroutine 使用：同一個交易同一時間只能執行一個查詢。
func (d *DB) RunInTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(bun.Tx); ok {
		return fn(ctx)
	}
	return d.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
}

// SQLTx 回傳 ctx 裡交易底下的 *sql.Tx，給只接受 database/sql 的程式（例如 River 的 insert-only client）用；
// 它和 Conn 是同一條連線，所以寫入會跟著交易 commit 或 rollback。ctx 裡沒有交易時 ok 為 false。
func SQLTx(ctx context.Context) (*sql.Tx, bool) {
	tx, ok := ctx.Value(txKey{}).(bun.Tx)
	if !ok {
		return nil, false
	}
	return tx.Tx, true
}
