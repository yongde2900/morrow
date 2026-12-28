# Cloudflare Stream

`VIDEO_HOST=cloudflare` 時，作品影片的上傳、轉檔和播放由 Cloudflare Stream 處理。`VIDEO_HOST=local` 不需要這份設定。

## 需要的設定

| 變數 | 取得方式 |
|---|---|
| `CLOUDFLARE_ACCOUNT_ID` | Cloudflare dashboard 右側的 Account ID |
| `CLOUDFLARE_STREAM_TOKEN` | My Profile → API Tokens，建立有 **Stream: Edit**（Stream Write）權限的 token |
| `CLOUDFLARE_STREAM_CUSTOMER_CODE` | Stream 頁面的播放網址 `customer-<code>.cloudflarestream.com` 中的 `<code>` |
| `CLOUDFLARE_STREAM_SIGNING_KEY_ID` | signing key 的 id（見「建立 signing key」） |
| `CLOUDFLARE_STREAM_SIGNING_KEY_PEM` | `POST /stream/keys` 回應的 `pem`，原樣貼上，是 base64 編碼的 PEM |
| `CLOUDFLARE_STREAM_WEBHOOK_SECRET` | 設定 webhook 時 Cloudflare 回傳；本機由 `make stream-webhook` 寫進 `.env` |

## 建立 signing key

```bash
curl -X POST "https://api.cloudflare.com/client/v4/accounts/$CLOUDFLARE_ACCOUNT_ID/stream/keys" \
  -H "Authorization: Bearer $CLOUDFLARE_STREAM_TOKEN"
```

回應的 `result.id` 填 `CLOUDFLARE_STREAM_SIGNING_KEY_ID`，`result.pem` 填 `CLOUDFLARE_STREAM_SIGNING_KEY_PEM`。每個環境（開發、正式）各建一把；私鑰只會出現在這次回應裡，存進設定後不要寫進 repo。server 用它在本機簽 token，不會每次呼叫 API。簽章網址的有效期限是 6 小時。

## Webhook 的限制

- **一個 Cloudflare 帳號只能有一個 webhook。**
- Cloudflare 不會送到 `localhost` 或內網 IP，本機開發要用 tunnel。
- **每次 `PUT` 設定 webhook 都會換一個新的 secret**，舊的立刻失效。換了之後要用新的 secret 更新設定並重啟 `apisrv`，否則所有 webhook 都會因為簽章錯誤收到 401。
- 開發和正式環境各用一個 Cloudflare 帳號，避免互相蓋掉 webhook 網址，也避免一邊的 `PUT` 讓另一邊的 secret 失效。

## 本機步驟

Quick Tunnel 的網址每次啟動都會變，所以每次開新的 tunnel 都要重做第 2、3 步。

1. `cloudflared tunnel --url http://localhost:8080`，記下印出的 `https://xxx.trycloudflare.com`（tunnel 可以在 apisrv 啟動前先開）
2. `make stream-webhook url=https://xxx.trycloudflare.com`：把 webhook 指向 `<url>/webhooks/video`，並把新的 secret 寫進根目錄 `.env`（不會印在終端機）
3. `make api`、`make worker`（先 `make db-up`、`make migrate`），讓它們讀到 secret

之後 tunnel 網址換了，要重跑 `make stream-webhook`，再重啟 `make api` 和 `make worker`。

沒開 tunnel 時 webhook 會漏掉，對帳工作每 5 分鐘會把卡住的作品補起來。

## 正式環境

不使用 `make stream-webhook`。直接呼叫 API：

```sh
curl -X PUT "https://api.cloudflare.com/client/v4/accounts/$CLOUDFLARE_ACCOUNT_ID/stream/webhook" \
  -H "Authorization: Bearer $CLOUDFLARE_STREAM_TOKEN" \
  --data '{"notificationUrl":"https://<正式網址>/webhooks/video"}'
```

把回應的 `result.secret` 放進部署平台的 secret 設定（`CLOUDFLARE_STREAM_WEBHOOK_SECRET`），再重新部署。

## 參考

- https://developers.cloudflare.com/stream/manage-video-library/using-webhooks/
- https://developers.cloudflare.com/stream/uploading-videos/direct-creator-uploads/
