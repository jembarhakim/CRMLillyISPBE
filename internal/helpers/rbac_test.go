package helpers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestNormalizeRole(t *testing.T) {
	cases := map[string]string{
		"ADMIN":            "SUPERADMIN",
		"superadmin":       "SUPERADMIN",
		"CUSTOMER SERVICE": "CUSTOMER_SERVICE",
		"manajemen":        "MANAJEMEN",
		"MANAGEMENT":       "MANAJEMEN",
		"Manager":          "MANAJEMEN",
		"teknisi":          "TECHNICIAN",
		"keuangan":         "FINANCE",
	}
	for input, want := range cases {
		if got := NormalizeRole(input); got != want {
			t.Errorf("NormalizeRole(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestRequireRolesMatrix(t *testing.T) {
	app := fiber.New()
	injectRole := func(c *fiber.Ctx) error {
		c.Locals("role", c.Get("X-Test-Role"))
		return c.Next()
	}
	okHandler := func(c *fiber.Ctx) error {
		return c.SendStatus(http.StatusOK)
	}

	app.Post("/kas", injectRole, RequireRoles("SUPERADMIN", "FINANCE"), okHandler)
	app.Post("/invoice/status", injectRole, RequireRoles("SUPERADMIN", "FINANCE"), okHandler)
	app.Get("/audit-logs", injectRole, RequireRoles("SUPERADMIN", "MANAJEMEN", "FINANCE"), okHandler)
	app.Post("/mikrotik/connect", injectRole, RequireRoles("SUPERADMIN", "NOC"), okHandler)

	tests := []struct {
		method string
		path   string
		role   string
		want   int
	}{
		// Kas & Invoice mutation: FINANCE & SUPERADMIN allowed; CS, MANAJEMEN, NOC, TECHNICIAN, CUSTOMER -> 403
		{http.MethodPost, "/kas", "FINANCE", http.StatusOK},
		{http.MethodPost, "/kas", "SUPERADMIN", http.StatusOK},
		{http.MethodPost, "/kas", "CUSTOMER_SERVICE", http.StatusForbidden},
		{http.MethodPost, "/kas", "MANAJEMEN", http.StatusForbidden},
		{http.MethodPost, "/kas", "TECHNICIAN", http.StatusForbidden},
		{http.MethodPost, "/kas", "CUSTOMER", http.StatusForbidden},
		{http.MethodPost, "/invoice/status", "FINANCE", http.StatusOK},
		{http.MethodPost, "/invoice/status", "CUSTOMER SERVICE", http.StatusForbidden},
		{http.MethodPost, "/invoice/status", "MANAJEMEN", http.StatusForbidden},

		// Audit Log: SUPERADMIN, MANAJEMEN, FINANCE allowed; CS & TECHNICIAN -> 403
		{http.MethodGet, "/audit-logs", "MANAJEMEN", http.StatusOK},
		{http.MethodGet, "/audit-logs", "MANAGEMENT", http.StatusOK},
		{http.MethodGet, "/audit-logs", "FINANCE", http.StatusOK},
		{http.MethodGet, "/audit-logs", "SUPERADMIN", http.StatusOK},
		{http.MethodGet, "/audit-logs", "CUSTOMER_SERVICE", http.StatusForbidden},
		{http.MethodGet, "/audit-logs", "TECHNICIAN", http.StatusForbidden},

		// Mikrotik config: SUPERADMIN & NOC allowed; FINANCE & CS -> 403
		{http.MethodPost, "/mikrotik/connect", "NOC", http.StatusOK},
		{http.MethodPost, "/mikrotik/connect", "FINANCE", http.StatusForbidden},
		{http.MethodPost, "/mikrotik/connect", "CUSTOMER_SERVICE", http.StatusForbidden},
	}

	for _, tc := range tests {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("X-Test-Role", tc.role)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test(%s %s role=%s) error: %v", tc.method, tc.path, tc.role, err)
		}
		if resp.StatusCode != tc.want {
			t.Errorf("%s %s with role %q returned %d, want %d", tc.method, tc.path, tc.role, resp.StatusCode, tc.want)
		}
	}
}
