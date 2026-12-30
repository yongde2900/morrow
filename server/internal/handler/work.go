package handler

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/domain/work"
)

func (h *Handler) ListStyleTags(ctx context.Context, req gen.ListStyleTagsRequestObject) (gen.ListStyleTagsResponseObject, error) {
	suggestions, err := h.work.SearchTags(ctx, string(req.Params.Category), stringValue(req.Params.Q))
	if err != nil {
		return nil, err
	}
	items := make([]gen.StyleTag, len(suggestions))
	for i, s := range suggestions {
		items[i] = gen.StyleTag{Id: s.Tag.ID.String(), Name: s.Tag.Name, WorkCount: s.WorkCount}
	}
	return gen.ListStyleTags200JSONResponse{Items: items}, nil
}

// parseServiceID 把 API 的服務 id 轉成 UUID；不是 UUID 的 id 不會對應到任何服務。
func parseServiceID(s *string) (*uuid.UUID, error) {
	if s == nil {
		return nil, nil
	}
	id, err := uuid.Parse(*s)
	if err != nil {
		return nil, designer.ErrServiceNotFound
	}
	return &id, nil
}

func (h *Handler) CreateMyWork(ctx context.Context, req gen.CreateMyWorkRequestObject) (gen.CreateMyWorkResponseObject, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	in := work.CreateInput{
		Description: stringValue(req.Body.Description),
		Tags:        req.Body.Tags,
		CoverTimeMS: req.Body.CoverTimeMs,
		SizeBytes:   req.Body.SizeBytes,
		Draft:       req.Body.Draft != nil && *req.Body.Draft,
	}
	serviceID, err := parseServiceID(req.Body.ServiceId)
	if err != nil {
		return nil, err
	}
	in.ServiceID = serviceID
	detail, uploadURL, err := h.work.Create(ctx, userID, in)
	if err != nil {
		return nil, err
	}
	return gen.CreateMyWork201JSONResponse{Work: h.toWork(*detail), UploadUrl: uploadURL}, nil
}

func (h *Handler) CancelMyWork(ctx context.Context, req gen.CancelMyWorkRequestObject) (gen.CancelMyWorkResponseObject, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	workID, err := uuid.Parse(req.WorkId)
	if err != nil {
		return nil, work.ErrWorkNotFound
	}
	if err := h.work.Delete(ctx, userID, workID); err != nil {
		return nil, err
	}
	return gen.CancelMyWork204Response{}, nil
}

func (h *Handler) UpdateMyWork(ctx context.Context, req gen.UpdateMyWorkRequestObject) (gen.UpdateMyWorkResponseObject, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	workID, err := uuid.Parse(req.WorkId)
	if err != nil {
		return nil, work.ErrWorkNotFound
	}
	detail, err := h.work.Update(ctx, userID, workID, work.UpdateInput{Unlisted: req.Body.Unlisted, Pinned: req.Body.Pinned, Draft: req.Body.Draft})
	if err != nil {
		return nil, err
	}
	return gen.UpdateMyWork200JSONResponse(h.toWork(*detail)), nil
}

func (h *Handler) UpdateMyWorkContent(ctx context.Context, req gen.UpdateMyWorkContentRequestObject) (gen.UpdateMyWorkContentResponseObject, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	workID, err := uuid.Parse(req.WorkId)
	if err != nil {
		return nil, work.ErrWorkNotFound
	}
	serviceID, err := parseServiceID(req.Body.ServiceId)
	if err != nil {
		return nil, err
	}
	detail, err := h.work.UpdateContent(ctx, userID, workID, work.ContentInput{
		Description: req.Body.Description,
		Tags:        req.Body.Tags,
		ServiceID:   serviceID,
		CoverTimeMS: req.Body.CoverTimeMs,
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateMyWorkContent200JSONResponse(h.toWork(*detail)), nil
}

func (h *Handler) ListMyWorks(ctx context.Context, req gen.ListMyWorksRequestObject) (gen.ListMyWorksResponseObject, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	filter := work.FilterAll
	if req.Params.Filter != nil {
		filter = work.MyWorkFilter(*req.Params.Filter)
	}
	page, err := h.work.ListMine(ctx, userID, filter, stringValue(req.Params.Cursor))
	if err != nil {
		return nil, err
	}
	return gen.ListMyWorks200JSONResponse(h.toWorkPage(page)), nil
}

func (h *Handler) GetFeed(ctx context.Context, req gen.GetFeedRequestObject) (gen.GetFeedResponseObject, error) {
	page, err := h.work.Feed(ctx, stringValue(req.Params.Cursor))
	if err != nil {
		return nil, err
	}
	return gen.GetFeed200JSONResponse(h.toWorkPage(page)), nil
}

func (h *Handler) ListDesignerWorks(ctx context.Context, req gen.ListDesignerWorksRequestObject) (gen.ListDesignerWorksResponseObject, error) {
	userID, err := uuid.Parse(req.UserId)
	if err != nil {
		// 不是 UUID 的 id 不會對應到任何設計師。
		return nil, designer.ErrDesignerNotFound
	}
	page, err := h.work.ListPublished(ctx, userID, stringValue(req.Params.Cursor))
	if err != nil {
		return nil, err
	}
	return gen.ListDesignerWorks200JSONResponse(h.toWorkPage(page)), nil
}

func (h *Handler) GetWork(ctx context.Context, req gen.GetWorkRequestObject) (gen.GetWorkResponseObject, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	workID, err := uuid.Parse(req.WorkId)
	if err != nil {
		return nil, work.ErrWorkNotFound
	}
	detail, err := h.work.Get(ctx, workID, userID)
	if err != nil {
		return nil, err
	}
	return gen.GetWork200JSONResponse(h.toWork(*detail)), nil
}

func (h *Handler) toWorkPage(p *work.Page) gen.WorkPage {
	items := make([]gen.Work, len(p.Items))
	for i, d := range p.Items {
		items[i] = h.toWork(d)
	}
	page := gen.WorkPage{Items: items}
	if p.NextCursor != "" {
		page.NextCursor = &p.NextCursor
	}
	return page
}

// toWork 轉成 API 的作品。網址由 work.Service.MediaURLs 依可見性決定：公開的用公開網址；已下架或被管理員下架的用只給本人的簽章網址；
// unlisted、pinned 依 UnlistedAt、PinnedAt 是否有值。下架原因只在 hidden 時給。
func (h *Handler) toWork(d work.Detail) gen.Work {
	w := d.Work
	out := gen.Work{
		Id:            w.ID.String(),
		Status:        gen.WorkStatus(w.Status),
		Description:   w.Description,
		Tags:          make([]gen.WorkTag, len(d.Tags)),
		DurationMs:    w.DurationMS,
		CreatedAt:     w.CreatedAt.UTC(),
		PublishedAt:   utcPtr(w.PublishedAt),
		Designer:      gen.WorkDesigner{UserId: d.Designer.UserID.String(), DisplayName: d.Designer.DisplayName},
		FailureReason: failureReason(w.FailureReason),
		Unlisted:      boolPtr(w.UnlistedAt != nil),
		Pinned:        boolPtr(w.PinnedAt != nil),
		CoverTimeMs:   &w.CoverTimeMS,
	}
	for i, t := range d.Tags {
		out.Tags[i] = gen.WorkTag{Id: t.ID.String(), Name: t.Name}
	}
	if d.Service != nil {
		out.Service = &gen.WorkService{
			Id:              d.Service.ID.String(),
			Name:            d.Service.Name,
			Price:           d.Service.Price,
			PriceIsStarting: d.Service.PriceIsStarting,
			DurationMinutes: d.Service.DurationMinutes,
		}
	}
	if w.Status == work.StatusHidden {
		out.HiddenReason = w.HiddenReason
	}
	if cover, playback := h.work.MediaURLs(&w, time.Now()); playback != "" {
		out.CoverUrl, out.PlaybackUrl = &cover, &playback
	}
	return out
}

func failureReason(r *work.FailureReason) *gen.WorkFailureReason {
	if r == nil {
		return nil
	}
	reason := gen.WorkFailureReason(*r)
	return &reason
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// boolPtr 給 API 不設必填、但 server 一律回傳的布林欄位；false 也要輸出。
func boolPtr(b bool) *bool { return &b }
