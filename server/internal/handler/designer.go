package handler

import (
	"context"
	"time"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
)

func (h *Handler) CreateDesignerApplication(ctx context.Context, req gen.CreateDesignerApplicationRequestObject) (gen.CreateDesignerApplicationResponseObject, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	skills := make([]designer.Skill, len(req.Body.Skills))
	for i, s := range req.Body.Skills {
		skills[i] = designer.Skill(s)
	}
	a, err := h.designer.Apply(ctx, userID, designer.ApplicationInput{
		DisplayName: req.Body.DisplayName,
		ShopName:    req.Body.ShopName,
		Instagram:   req.Body.Instagram,
		Skills:      skills,
	})
	if err != nil {
		return nil, err
	}
	return gen.CreateDesignerApplication201JSONResponse(toDesignerApplication(a)), nil
}

func (h *Handler) GetMyDesignerApplication(ctx context.Context, _ gen.GetMyDesignerApplicationRequestObject) (gen.GetMyDesignerApplicationResponseObject, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	a, err := h.designer.LatestApplication(ctx, userID)
	if err != nil {
		return nil, err
	}
	var res gen.GetMyDesignerApplication200JSONResponse
	if a != nil {
		application := toDesignerApplication(a)
		res.Application = &application
	}
	return res, nil
}

func toDesignerApplication(a *designer.Application) gen.DesignerApplication {
	skills := make([]gen.DesignerSkill, len(a.Skills))
	for i, s := range a.Skills {
		skills[i] = gen.DesignerSkill(s)
	}
	var reviewedAt *time.Time
	if a.ReviewedAt != nil {
		t := a.ReviewedAt.UTC()
		reviewedAt = &t
	}
	return gen.DesignerApplication{
		Id:              a.ID.String(),
		Status:          gen.DesignerApplicationStatus(a.Status),
		DisplayName:     a.DisplayName,
		ShopName:        a.ShopName,
		Instagram:       a.Instagram,
		Skills:          skills,
		RejectionReason: a.RejectionReason,
		CreatedAt:       a.CreatedAt.UTC(),
		ReviewedAt:      reviewedAt,
	}
}
