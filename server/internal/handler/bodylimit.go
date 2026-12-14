package handler

import (
	"bytes"
	"io"
	"net/http"
	"strings"
)

// limitBody 拒絕超過 max 位元組的請求本文（413 PAYLOAD_TOO_LARGE）；路徑以 skipPrefix 開頭的請求不受限。
// 本文先整個讀進記憶體再交給下一層，所以沒有 Content-Length 的請求也一樣擋得住。
func limitBody(max int64, skipPrefix string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, skipPrefix) {
				next.ServeHTTP(w, r)
				return
			}
			if r.ContentLength > max {
				writeTooLarge(w)
				return
			}
			if r.Body != nil && r.Body != http.NoBody {
				body, err := io.ReadAll(io.LimitReader(r.Body, max+1))
				if err != nil {
					requestErrorHandler(w, r, err)
					return
				}
				if int64(len(body)) > max {
					writeTooLarge(w)
					return
				}
				r.Body = io.NopCloser(bytes.NewReader(body))
			}
			next.ServeHTTP(w, r)
		})
	}
}

func writeTooLarge(w http.ResponseWriter) {
	writeProblem(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "請求內容太大")
}
