package handler

import (
	"context"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/auth"
)

func (h *Handler) Register(ctx context.Context, req gen.RegisterRequestObject) (gen.RegisterResponseObject, error) {
	res, err := h.auth.Register(ctx, req.Body.Email, req.Body.Password)
	if err != nil {
		return nil, err
	}
	return gen.Register201JSONResponse(toAuthResult(res)), nil
}

func (h *Handler) Login(ctx context.Context, req gen.LoginRequestObject) (gen.LoginResponseObject, error) {
	res, err := h.auth.Login(ctx, req.Body.Email, req.Body.Password)
	if err != nil {
		return nil, err
	}
	return gen.Login200JSONResponse(toAuthResult(res)), nil
}

func (h *Handler) Logout(ctx context.Context, _ gen.LogoutRequestObject) (gen.LogoutResponseObject, error) {
	if err := h.auth.Logout(ctx); err != nil {
		return nil, err
	}
	return gen.Logout204Response{}, nil
}

func (h *Handler) GetMe(ctx context.Context, _ gen.GetMeRequestObject) (gen.GetMeResponseObject, error) {
	u, err := h.auth.Me(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetMe200JSONResponse(toUser(u)), nil
}

func toUser(u *auth.User) gen.User {
	return gen.User{Id: u.ID.String(), Email: u.Email, CreatedAt: u.CreatedAt.UTC()}
}

func toAuthResult(res *auth.AuthResult) gen.AuthResult {
	return gen.AuthResult{Token: res.Token, User: toUser(res.User)}
}
