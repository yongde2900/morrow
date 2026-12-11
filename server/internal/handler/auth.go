package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/domain/auth"
)

func (h *Handler) Register(ctx context.Context, req gen.RegisterRequestObject) (gen.RegisterResponseObject, error) {
	res, err := h.auth.Register(ctx, req.Body.Email, req.Body.Password)
	if err != nil {
		return nil, err
	}
	// 新帳號不可能是設計師。
	return gen.Register201JSONResponse(toAuthResult(res, false)), nil
}

func (h *Handler) Login(ctx context.Context, req gen.LoginRequestObject) (gen.LoginResponseObject, error) {
	res, err := h.auth.Login(ctx, req.Body.Email, req.Body.Password)
	var pending *auth.PendingDeletionError
	if errors.As(err, &pending) {
		return pendingDeletionResponse(pending), nil
	}
	if err != nil {
		return nil, err
	}
	isDesigner, err := h.designer.IsDesigner(ctx, res.User.ID)
	if err != nil {
		return nil, err
	}
	return gen.Login200JSONResponse(toAuthResult(res, isDesigner)), nil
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
	isDesigner, err := h.designer.IsDesigner(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	return gen.GetMe200JSONResponse(toUser(u, isDesigner)), nil
}

func (h *Handler) RequestAccountDeletion(ctx context.Context, req gen.RequestAccountDeletionRequestObject) (gen.RequestAccountDeletionResponseObject, error) {
	scheduled, err := h.account.RequestDeletion(ctx, req.Body.Password)
	if err != nil {
		return nil, err
	}
	return gen.RequestAccountDeletion200JSONResponse{ScheduledAt: scheduled.UTC()}, nil
}

func (h *Handler) CancelAccountDeletion(ctx context.Context, req gen.CancelAccountDeletionRequestObject) (gen.CancelAccountDeletionResponseObject, error) {
	res, err := h.account.CancelDeletion(ctx, req.Body.CancelToken)
	if err != nil {
		return nil, err
	}
	isDesigner, err := h.designer.IsDesigner(ctx, res.User.ID)
	if err != nil {
		return nil, err
	}
	return gen.CancelAccountDeletion200JSONResponse(toAuthResult(res, isDesigner)), nil
}

// pendingDeletionResponse 是登入刪除中帳號的 403 Problem，帶刪除時間和取消憑證。
func pendingDeletionResponse(pending *auth.PendingDeletionError) gen.LoginResponseObject {
	scheduled := pending.ScheduledAt.UTC()
	body := newProblem(http.StatusForbidden, auth.CodeAccountPendingDeletion, auth.TitleAccountPendingDeletion)
	body.DeletionScheduledAt, body.DeletionCancelToken = &scheduled, &pending.CancelToken
	return gen.LogindefaultApplicationProblemPlusJSONResponse{StatusCode: http.StatusForbidden, Body: body}
}

func toUser(u *auth.User, isDesigner bool) gen.User {
	return gen.User{Id: u.ID.String(), Email: u.Email, CreatedAt: u.CreatedAt.UTC(), IsDesigner: isDesigner}
}

func toAuthResult(res *auth.AuthResult, isDesigner bool) gen.AuthResult {
	return gen.AuthResult{Token: res.Token, User: toUser(res.User, isDesigner)}
}
