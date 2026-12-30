OASDIFF := go run github.com/oasdiff/oasdiff@v1.42.0
BASE_REF ?= origin/main
# 讀取本機 .env（docker compose 也讀同一份），讓 MORROW_DB_PORT 同時決定 compose 的 port 和下面的連線字串
-include .env
DB_PORT := $(or $(MORROW_DB_PORT),5432)
DATABASE_URL ?= postgres://morrow:morrow@localhost:$(DB_PORT)/morrow?sslmode=disable
TEST_DATABASE_URL ?= postgres://morrow:morrow@localhost:$(DB_PORT)/morrow?sslmode=disable
REDIS_PORT := $(or $(MORROW_REDIS_PORT),6379)
REDIS_URL ?= redis://localhost:$(REDIS_PORT)/0
TEST_REDIS_URL ?= redis://localhost:$(REDIS_PORT)/0
export MORROW_DB_PORT DATABASE_URL TEST_DATABASE_URL MORROW_REDIS_PORT REDIS_URL TEST_REDIS_URL
export VIDEO_HOST LOCAL_VIDEO_DIR LOCAL_VIDEO_BASE_URL CLOUDFLARE_ACCOUNT_ID CLOUDFLARE_STREAM_TOKEN CLOUDFLARE_STREAM_CUSTOMER_CODE CLOUDFLARE_STREAM_SIGNING_KEY_ID CLOUDFLARE_STREAM_SIGNING_KEY_PEM CLOUDFLARE_STREAM_WEBHOOK_SECRET

.PHONY: api worker gen check-gen breaking test db-up db-down migrate migrate-create designer-applications designer-approve designer-reject work-hide work-unhide stream-webhook

## 從 api/openapi.yaml 重新產生 Go 和 TS 程式碼
gen:
	cd server && go generate ./...
	pnpm --filter mobile gen

## 確認 commit 的產生程式碼是最新的（CI 用）
check-gen: gen
	git add -N . && git diff --exit-code

## 檢查 openapi.yaml 和 $(BASE_REF) 相比有沒有破壞性變更
# response 的 enum 加值（例如新的錯誤碼）只列成警告，不擋 CI；App 靠 typecheck 發現新值
breaking:
	git show $(BASE_REF):api/openapi.yaml > .oasdiff-base.yaml
	$(OASDIFF) breaking .oasdiff-base.yaml api/openapi.yaml --severity-levels api/oasdiff-levels.txt --fail-on ERR; \
	  status=$$?; rm -f .oasdiff-base.yaml; exit $$status

test:
	cd server && go vet ./... && go test ./...
	pnpm --filter mobile typecheck
	pnpm --filter mobile test --ci

## 啟動本機 Postgres 和 Redis，等到可以連線才返回
db-up:
	docker compose up -d --wait db redis

## 停止本機 Postgres 和 Redis（保留資料）
db-down:
	docker compose down

## 套用所有尚未執行的 migration
migrate:
	cd server && go run ./cmd/dbmigrate up

## 建立一對新的 migration 檔案：make migrate-create name=create_users
migrate-create:
	cd server && go run ./cmd/dbmigrate create $(name)

## 列出審核中的設計師申請（管理後台完成前的暫時做法）
designer-applications:
	cd server && go run ./cmd/designer-review list

## 核准設計師申請：make designer-approve id=<id>（管理後台完成前的暫時做法）
designer-approve:
	cd server && go run ./cmd/designer-review approve $(id)

## 駁回設計師申請：make designer-reject id=<id> reason="<原因>"（管理後台完成前的暫時做法）
designer-reject:
	cd server && go run ./cmd/designer-review reject $(id) "$(reason)"

## 下架作品：make work-hide id=<id> reason="<原因>"（管理後台完成前的暫時做法）
work-hide:
	cd server && go run ./cmd/work-review hide $(id) "$(reason)"

## 恢復被下架的作品：make work-unhide id=<id>（管理後台完成前的暫時做法）
work-unhide:
	cd server && go run ./cmd/work-review unhide $(id)

## 啟動 API 伺服器（先 make db-up、make migrate）
api:
	cd server && go run ./cmd/apisrv

## 啟動背景工作（先 make db-up、make migrate）
worker:
	cd server && go run ./cmd/worker

## 把 Cloudflare Stream 的 webhook 指向 url，並把新的 secret 寫進 .env：make stream-webhook url=https://xxx.trycloudflare.com（開發用）
stream-webhook:
	cd server && go run ./cmd/stream-webhook $(url)
