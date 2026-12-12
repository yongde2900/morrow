package handler

import (
	"context"
	"time"

	"github.com/google/uuid"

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

func (h *Handler) GetDesigner(ctx context.Context, req gen.GetDesignerRequestObject) (gen.GetDesignerResponseObject, error) {
	userID, err := uuid.Parse(req.UserId)
	if err != nil {
		// 不是 UUID 的 id 不會對應到任何設計師。
		return nil, designer.ErrDesignerNotFound
	}
	p, err := h.designer.Profile(ctx, userID)
	if err != nil {
		return nil, err
	}
	return gen.GetDesigner200JSONResponse(toDesignerProfile(p)), nil
}

func (h *Handler) UpdateMyDesignerContact(ctx context.Context, req gen.UpdateMyDesignerContactRequestObject) (gen.UpdateMyDesignerContactResponseObject, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	d, err := h.designer.UpdateContact(ctx, userID, designer.ContactInput{
		LineID:     stringValue(req.Body.LineId),
		Instagram:  stringValue(req.Body.Instagram),
		Phone:      stringValue(req.Body.Phone),
		BookingURL: stringValue(req.Body.BookingUrl),
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateMyDesignerContact200JSONResponse{
		LineId:     d.LineID,
		Instagram:  d.Instagram,
		Phone:      d.Phone,
		BookingUrl: d.BookingURL,
	}, nil
}

// stringValue 回傳 s 指到的字串；沒送的欄位（nil）當成空字串。
func stringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func toDesignerProfile(p *designer.Profile) gen.DesignerProfile {
	d := p.Designer
	services := make([]gen.DesignerService, len(p.Services))
	for i, item := range p.Services {
		services[i] = toDesignerService(item)
	}
	return gen.DesignerProfile{
		UserId:      d.UserID.String(),
		DisplayName: d.DisplayName,
		Skills:      toDesignerSkills(d.Skills),
		Instagram:   d.Instagram,
		LineId:      d.LineID,
		Phone:       d.Phone,
		BookingUrl:  d.BookingURL,
		Services:    services,
	}
}

func toDesignerService(item designer.ServiceItem) gen.DesignerService {
	return gen.DesignerService{
		Id:              item.ID.String(),
		Name:            item.Name,
		DurationMinutes: item.DurationMinutes,
		Price:           item.Price,
		PriceIsStarting: item.PriceIsStarting,
	}
}

func toDesignerSkills(skills []designer.Skill) []gen.DesignerSkill {
	out := make([]gen.DesignerSkill, len(skills))
	for i, s := range skills {
		out[i] = gen.DesignerSkill(s)
	}
	return out
}

func toDesignerApplication(a *designer.Application) gen.DesignerApplication {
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
		Skills:          toDesignerSkills(a.Skills),
		RejectionReason: a.RejectionReason,
		CreatedAt:       a.CreatedAt.UTC(),
		ReviewedAt:      reviewedAt,
	}
}
