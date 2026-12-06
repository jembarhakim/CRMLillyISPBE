package auditlog

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"

	"github.com/gofiber/fiber/v2"
)

type fakeAuditRepo struct{}

func (f *fakeAuditRepo) List(filter FilterParams) (ListResult, error) {
	return ListResult{
		Items:      []entities.AuditLog{{ID: "log-1", Action: "update", Entity: "invoice", RecordID: "inv-1"}},
		Total:      1,
		Page:       filter.Page,
		Limit:      filter.Limit,
		TotalPages: 1,
	}, nil
}

func (f *fakeAuditRepo) GetByID(id string) (entities.AuditLog, error) {
	return entities.AuditLog{ID: id, Action: "update", Entity: "invoice", RecordID: "inv-1"}, nil
}

func TestAuditLogRoutesAreAppendOnlyAndProtected(t *testing.T) {
	h := NewHandler(NewService(&fakeAuditRepo{}))
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("role", c.Get("X-Test-Role"))
		return c.Next()
	})
	grp := app.Group("/audit-logs", helpers.RequireRoles("SUPERADMIN", "MANAJEMEN", "FINANCE"))
	grp.Get("/", h.List)
	grp.Get("/:id", h.GetByID)
	grp.Post("/", h.RejectImmutableMutation)
	grp.Put("/:id", h.RejectImmutableMutation)
	grp.Patch("/:id", h.RejectImmutableMutation)
	grp.Delete("/:id", h.RejectImmutableMutation)

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		path := "/audit-logs/log-1"
		if method == http.MethodPost {
			path = "/audit-logs/"
		}
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("X-Test-Role", "SUPERADMIN")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test(%s) error: %v", method, err)
		}
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s status = %d, want 405", method, path, resp.StatusCode)
		}
	}

	reqGet := httptest.NewRequest(http.MethodGet, "/audit-logs/", nil)
	reqGet.Header.Set("X-Test-Role", "MANAJEMEN")
	respGet, err := app.Test(reqGet)
	if err != nil || respGet.StatusCode != http.StatusOK {
		t.Fatalf("GET /audit-logs/ for MANAJEMEN failed: status=%v err=%v", respGet, err)
	}

	reqDenied := httptest.NewRequest(http.MethodGet, "/audit-logs/", nil)
	reqDenied.Header.Set("X-Test-Role", "TECHNICIAN")
	respDenied, err := app.Test(reqDenied)
	if err != nil || respDenied.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /audit-logs/ for TECHNICIAN should return 403, got status=%v err=%v", respDenied.StatusCode, err)
	}
}
