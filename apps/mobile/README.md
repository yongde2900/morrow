# Morrow App

Morrow 的 Expo App（iOS 先上架）。

- 開發規則與分層：根目錄 `CLAUDE.md`
- 技術選型：`docs/tech-stack.md`

## 開發

```bash
pnpm install          # 在 repo 根目錄執行
pnpm --filter mobile start
```

API 程式碼由 `api/openapi.yaml` 產生，在 repo 根目錄執行 `make gen`。
