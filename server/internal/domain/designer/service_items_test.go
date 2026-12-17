package designer

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

func validItem(name string) ServiceItemInput {
	return ServiceItemInput{Name: name, Price: 800}
}

// newDesigner 建一位使用者並讓他成為設計師。
func newDesigner(t *testing.T) (*Service, uuid.UUID) {
	t.Helper()
	s, d := newTestService(t)
	userID := createUser(t, d)
	makeDesigner(t, d, userID)
	return s, userID
}

func addItems(t *testing.T, s *Service, userID uuid.UUID, names ...string) []uuid.UUID {
	t.Helper()
	ids := make([]uuid.UUID, len(names))
	for i, name := range names {
		item, err := s.AddServiceItem(context.Background(), userID, validItem(name))
		if err != nil {
			t.Fatalf("AddServiceItem(%q) error = %v", name, err)
		}
		ids[i] = item.ID
	}
	return ids
}

func itemNames(t *testing.T, s *Service, userID uuid.UUID) []string {
	t.Helper()
	p, err := s.Profile(context.Background(), userID)
	if err != nil {
		t.Fatalf("Profile() error = %v", err)
	}
	names := []string{}
	for _, item := range p.Services {
		names = append(names, item.Name)
	}
	return names
}

func TestAddServiceItemAppendsAtEnd(t *testing.T) {
	s, userID := newDesigner(t)
	ctx := context.Background()
	minutes := 90

	for i, name := range []string{"剪髮", "染髮", "燙髮"} {
		item, err := s.AddServiceItem(ctx, userID, ServiceItemInput{
			Name: " " + name + "​ ", DurationMinutes: &minutes, Price: 1200, PriceIsStarting: true,
		})
		if err != nil {
			t.Fatalf("AddServiceItem() error = %v", err)
		}
		if item.Position != i || item.Name != name {
			t.Fatalf("item = %+v, want position %d name %s", item, i, name)
		}
	}

	p, err := s.Profile(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	got := p.Services[0]
	if got.Name != "剪髮" || got.DurationMinutes == nil || *got.DurationMinutes != 90 || got.Price != 1200 || !got.PriceIsStarting {
		t.Fatalf("stored item = %+v", got)
	}
}

func TestServiceItemValidation(t *testing.T) {
	s, userID := newDesigner(t)
	ctx := context.Background()
	existing := addItems(t, s, userID, "剪髮")[0]
	minutes := func(n int) *int { return &n }

	cases := []struct {
		name string
		in   ServiceItemInput
		want error
	}{
		{"只有零寬字元", ServiceItemInput{Name: "​"}, ErrInvalidServiceName},
		{"控制字元", ServiceItemInput{Name: "剪\n髮"}, ErrInvalidServiceName},
		{"名稱 41 字", ServiceItemInput{Name: strings.Repeat("剪", 41)}, ErrInvalidServiceName},
		{"時間 4", ServiceItemInput{Name: "a", DurationMinutes: minutes(4)}, ErrInvalidServiceDuration},
		{"時間 601", ServiceItemInput{Name: "a", DurationMinutes: minutes(601)}, ErrInvalidServiceDuration},
		{"價格 -1", ServiceItemInput{Name: "a", Price: -1}, ErrInvalidServicePrice},
		{"價格 1000001", ServiceItemInput{Name: "a", Price: 1_000_001}, ErrInvalidServicePrice},
		{"名稱 40 字、時間 5、價格 0", ServiceItemInput{Name: strings.Repeat("剪", 40), DurationMinutes: minutes(5)}, nil},
		{"時間 600、價格 1000000", ServiceItemInput{Name: "a", DurationMinutes: minutes(600), Price: 1_000_000}, nil},
		{"時間不填", ServiceItemInput{Name: "a"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := s.AddServiceItem(ctx, userID, c.in); !errors.Is(err, c.want) {
				t.Errorf("AddServiceItem() error = %v, want %v", err, c.want)
			}
			if _, err := s.UpdateServiceItem(ctx, userID, existing, c.in); !errors.Is(err, c.want) {
				t.Errorf("UpdateServiceItem() error = %v, want %v", err, c.want)
			}
		})
	}
}

func TestAddServiceItemLimit(t *testing.T) {
	s, userID := newDesigner(t)
	ctx := context.Background()
	addItems(t, s, userID, slices.Repeat([]string{"剪髮"}, 29)...)

	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = s.AddServiceItem(ctx, userID, validItem("染髮"))
		})
	}
	wg.Wait()

	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("errors = %v, want exactly one success", errs)
	}
	if err := errors.Join(errs...); !errors.Is(err, ErrTooManyServices) {
		t.Fatalf("error = %v, want ErrTooManyServices", err)
	}
	if n := len(itemNames(t, s, userID)); n != 30 {
		t.Fatalf("services = %d, want 30", n)
	}
	if _, err := s.AddServiceItem(ctx, userID, validItem("燙髮")); !errors.Is(err, ErrTooManyServices) {
		t.Fatalf("31st AddServiceItem() error = %v, want ErrTooManyServices", err)
	}
}

func TestUpdateAndDeleteServiceItem(t *testing.T) {
	s, userID := newDesigner(t)
	ctx := context.Background()
	ids := addItems(t, s, userID, "剪髮", "染髮")
	minutes := 120

	got, err := s.UpdateServiceItem(ctx, userID, ids[1], ServiceItemInput{Name: "漂髮", DurationMinutes: &minutes, Price: 2000, PriceIsStarting: true})
	if err != nil {
		t.Fatalf("UpdateServiceItem() error = %v", err)
	}
	if got.ID != ids[1] || got.Name != "漂髮" || *got.DurationMinutes != 120 || got.Price != 2000 || !got.PriceIsStarting || got.Position != 1 || got.CreatedAt.IsZero() {
		t.Fatalf("updated = %+v", got)
	}

	// 整筆取代：沒填時間就清掉。
	got, err = s.UpdateServiceItem(ctx, userID, ids[1], validItem("漂髮"))
	if err != nil {
		t.Fatalf("UpdateServiceItem() error = %v", err)
	}
	if got.DurationMinutes != nil || got.PriceIsStarting {
		t.Fatalf("updated = %+v, want duration and starting cleared", got)
	}

	if err := s.DeleteServiceItem(ctx, userID, ids[0]); err != nil {
		t.Fatalf("DeleteServiceItem() error = %v", err)
	}
	if names, want := itemNames(t, s, userID), []string{"漂髮"}; !slices.Equal(names, want) {
		t.Fatalf("services = %v, want %v", names, want)
	}
}

func TestServiceItemNotFound(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID, otherID := createUser(t, d), createUser(t, d)
	makeDesigner(t, d, userID)
	makeDesigner(t, d, otherID)
	others := addItems(t, s, otherID, "別人的服務")[0]

	for _, id := range []uuid.UUID{others, uuid.New()} {
		if _, err := s.UpdateServiceItem(ctx, userID, id, validItem("a")); !errors.Is(err, ErrServiceNotFound) {
			t.Errorf("UpdateServiceItem() error = %v, want ErrServiceNotFound", err)
		}
		if err := s.DeleteServiceItem(ctx, userID, id); !errors.Is(err, ErrServiceNotFound) {
			t.Errorf("DeleteServiceItem() error = %v, want ErrServiceNotFound", err)
		}
	}
	if names, want := itemNames(t, s, otherID), []string{"別人的服務"}; !slices.Equal(names, want) {
		t.Fatalf("other services = %v, want %v", names, want)
	}
}

func TestServiceItemsRequireDesigner(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID := createUser(t, d)

	_, addErr := s.AddServiceItem(ctx, userID, validItem("a"))
	_, updateErr := s.UpdateServiceItem(ctx, userID, uuid.New(), validItem("a"))
	deleteErr := s.DeleteServiceItem(ctx, userID, uuid.New())
	_, reorderErr := s.ReorderServiceItems(ctx, userID, []uuid.UUID{})

	for i, err := range []error{addErr, updateErr, deleteErr, reorderErr} {
		if !errors.Is(err, ErrNotDesigner) {
			t.Errorf("call %d error = %v, want ErrNotDesigner", i, err)
		}
	}
}

func TestReorderServiceItems(t *testing.T) {
	s, userID := newDesigner(t)
	ids := addItems(t, s, userID, "剪髮", "染髮", "燙髮")

	got, err := s.ReorderServiceItems(context.Background(), userID, []uuid.UUID{ids[2], ids[1], ids[0]})
	if err != nil {
		t.Fatalf("ReorderServiceItems() error = %v", err)
	}
	for i, item := range got {
		if item.Position != i || item.ID != ids[2-i] {
			t.Fatalf("result[%d] = %+v", i, item)
		}
	}
	if names, want := itemNames(t, s, userID), []string{"燙髮", "染髮", "剪髮"}; !slices.Equal(names, want) {
		t.Fatalf("services = %v, want %v", names, want)
	}
	stored, err := s.store.serviceItems(context.Background(), userID)
	if err != nil {
		t.Fatalf("serviceItems() error = %v", err)
	}
	for _, item := range stored {
		if !item.UpdatedAt.Equal(got[0].UpdatedAt) {
			t.Fatalf("%s updated_at = %v, want %v", item.Name, item.UpdatedAt, got[0].UpdatedAt)
		}
	}
}

func TestReorderServiceItemsRequiresExactSet(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID, otherID := createUser(t, d), createUser(t, d)
	makeDesigner(t, d, userID)
	makeDesigner(t, d, otherID)
	ids := addItems(t, s, userID, "剪髮", "染髮", "燙髮")
	others := addItems(t, s, otherID, "別人的服務")[0]

	for name, order := range map[string][]uuid.UUID{
		"少一個":     {ids[2], ids[1]},
		"多一個":     {ids[2], ids[1], ids[0], uuid.New()},
		"重複":      {ids[2], ids[1], ids[1]},
		"含別人的 id": {ids[2], ids[1], others},
	} {
		if _, err := s.ReorderServiceItems(ctx, userID, order); !errors.Is(err, ErrInvalidServiceOrder) {
			t.Errorf("%s: error = %v, want ErrInvalidServiceOrder", name, err)
		}
	}
	if names, want := itemNames(t, s, userID), []string{"剪髮", "染髮", "燙髮"}; !slices.Equal(names, want) {
		t.Fatalf("services = %v, want %v", names, want)
	}
}

func TestDeleteUserDataRemovesServiceItems(t *testing.T) {
	s, d := newTestService(t)
	userID := createUser(t, d)
	makeDesigner(t, d, userID)
	addItems(t, s, userID, "剪髮")

	if err := d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error { return s.DeleteUserData(ctx, tx, userID) }); err != nil {
		t.Fatalf("DeleteUserData() error = %v", err)
	}
	if n := count(t, d, "SELECT count(*) FROM designer_services WHERE designer_id = ?", userID); n != 0 {
		t.Fatalf("designer_services = %d, want 0", n)
	}
}

func TestServiceItemsByID(t *testing.T) {
	s, userID := newDesigner(t)
	ctx := context.Background()
	ids := addItems(t, s, userID, "剪髮", "染髮")

	got, err := s.ServiceItemsByID(ctx, []uuid.UUID{ids[0], ids[1], uuid.Must(uuid.NewV7())})
	if err != nil {
		t.Fatalf("ServiceItemsByID() error = %v", err)
	}
	if len(got) != 2 || got[ids[0]].Name != "剪髮" || got[ids[1]].Name != "染髮" {
		t.Errorf("ServiceItemsByID() = %+v", got)
	}

	got, err = s.ServiceItemsByID(ctx, []uuid.UUID{})
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("empty ids: got %v, %v; want empty non-nil map", got, err)
	}
}
