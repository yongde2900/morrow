// Package apperr 定義領域回傳給 handler 的錯誤；handler 把它轉成 RFC 9457 Problem。
package apperr

// Error 是會回給 App 的錯誤：Code 給 App 判斷，Status 是 HTTP status，Title 是給人看的說明。
type Error struct {
	Code   string
	Status int
	Title  string
	// Extensions 是併進 Problem 的額外欄位，key 就是 API 的欄位名稱。
	Extensions map[string]any
}

// New 建立一個 Error。領域通常把它宣告成 package 層級的變數，再用 errors.Is 比對。
func New(code string, status int, title string) *Error {
	return &Error{Code: code, Status: status, Title: title}
}

func (e *Error) Error() string {
	return e.Code + ": " + e.Title
}

// WithExtensions 回傳帶額外欄位的副本，不修改 e。
func (e *Error) WithExtensions(ext map[string]any) *Error {
	c := *e
	c.Extensions = ext
	return &c
}

// Is 讓 errors.Is 依 Code 比對，WithExtensions 的副本仍等於原本的錯誤變數。
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t != nil && t.Code == e.Code
}
