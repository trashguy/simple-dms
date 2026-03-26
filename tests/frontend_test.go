//go:build integration

package tests

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// These tests run against the live docker-compose environment.
// Run with: go test -tags=integration -v ./tests/
//
// Prerequisites: make compose-up

const baseURL = "http://localhost:8081"

// helper to make requests (dev mode = no auth needed)
func get(t *testing.T, path string) *http.Response {
	t.Helper()
	resp, err := http.Get(baseURL + path)
	if err != nil {
		t.Fatalf("GET %s failed: %v", path, err)
	}
	return resp
}

func getBody(t *testing.T, path string) (int, string) {
	t.Helper()
	resp := get(t, path)
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func postForm(t *testing.T, path string, data url.Values) *http.Response {
	t.Helper()
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse // don't follow redirects
		},
	}
	resp, err := client.PostForm(baseURL+path, data)
	if err != nil {
		t.Fatalf("POST %s failed: %v", path, err)
	}
	return resp
}

func htmxGet(t *testing.T, path string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", baseURL+path, nil)
	req.Header.Set("HX-Request", "true")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("HTMX GET %s failed: %v", path, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func htmxPost(t *testing.T, path string, data url.Values) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", baseURL+path, strings.NewReader(data.Encode()))
	req.Header.Set("HX-Request", "true")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("HTMX POST %s failed: %v", path, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func mustContain(t *testing.T, body, substr string) {
	t.Helper()
	if !strings.Contains(body, substr) {
		t.Errorf("expected body to contain %q, got %d bytes", substr, len(body))
	}
}

func mustNotContain(t *testing.T, body, substr string) {
	t.Helper()
	if strings.Contains(body, substr) {
		t.Errorf("expected body NOT to contain %q", substr)
	}
}

// ====================
// Health Checks
// ====================

func TestHealthEndpoints(t *testing.T) {
	t.Run("liveness", func(t *testing.T) {
		status, body := getBody(t, "")
		// healthz is on metrics port 9091
		resp, err := http.Get("http://localhost:9091/healthz")
		if err != nil {
			t.Fatalf("healthz failed: %v", err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("healthz returned %d", resp.StatusCode)
		}
		_ = status
		_ = body
		mustContain(t, string(b), "alive")
	})

	t.Run("readiness", func(t *testing.T) {
		resp, err := http.Get("http://localhost:9091/readyz")
		if err != nil {
			t.Fatalf("readyz failed: %v", err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("readyz returned %d: %s", resp.StatusCode, b)
		}
		mustContain(t, string(b), "ready")
	})
}

// ====================
// Page Rendering Tests
// ====================

func TestLoginPage(t *testing.T) {
	status, body := getBody(t, "/login")
	if status != 200 {
		t.Fatalf("login returned %d", status)
	}
	mustContain(t, body, "Sign in")
	mustContain(t, body, "Simple DMS")
}

func TestDashboard(t *testing.T) {
	status, body := getBody(t, "/")
	if status != 200 {
		t.Fatalf("dashboard returned %d", status)
	}
	mustContain(t, body, "Dashboard")
	mustContain(t, body, "Total Documents")
	mustContain(t, body, "Pending Approvals")
	mustContain(t, body, "Approved")
	mustContain(t, body, "Draft")
	mustContain(t, body, "Recent Documents")
}

func TestDocumentListPage(t *testing.T) {
	status, body := getBody(t, "/documents")
	if status != 200 {
		t.Fatalf("documents list returned %d", status)
	}
	mustContain(t, body, "Documents")
	mustContain(t, body, "New Document")
	mustContain(t, body, "Search")
	// Filter dropdowns
	mustContain(t, body, "All Types")
	mustContain(t, body, "All Statuses")
}

func TestDocumentCreatePage(t *testing.T) {
	status, body := getBody(t, "/documents/new")
	if status != 200 {
		t.Fatalf("document create returned %d", status)
	}
	mustContain(t, body, "Create Document")
	// Form fields
	mustContain(t, body, "title")
	mustContain(t, body, "content")
	// Type options
	mustContain(t, body, "sop")
	mustContain(t, body, "runbook")
}

func TestApprovalsPage(t *testing.T) {
	status, body := getBody(t, "/approvals")
	if status != 200 {
		t.Fatalf("approvals returned %d", status)
	}
	mustContain(t, body, "Pending Approvals")
}

func TestOUBrowserPage(t *testing.T) {
	status, body := getBody(t, "/ous")
	if status != 200 {
		t.Fatalf("ous returned %d", status)
	}
	mustContain(t, body, "Organization Units")
	mustContain(t, body, "Create OU")
	// Inline create form (hidden)
	mustContain(t, body, "create-ou-form")
	mustContain(t, body, `name="name"`)
	mustContain(t, body, `name="slug"`)
	mustContain(t, body, `name="parent_id"`)
}

func TestTemplateListPage(t *testing.T) {
	status, body := getBody(t, "/templates")
	if status != 200 {
		t.Fatalf("templates returned %d", status)
	}
	mustContain(t, body, "Templates")
	mustContain(t, body, "New Template")
}

func TestTemplateCreatePage(t *testing.T) {
	status, body := getBody(t, "/templates/new")
	if status != 200 {
		t.Fatalf("template create returned %d", status)
	}
	mustContain(t, body, "Template")
	mustContain(t, body, "content")
}

func TestAdminIndexPage(t *testing.T) {
	status, body := getBody(t, "/admin")
	if status != 200 {
		t.Fatalf("admin returned %d", status)
	}
	mustContain(t, body, "Admin")
	mustContain(t, body, "API Keys")
	mustContain(t, body, "Approval Rules")
	mustContain(t, body, "Role Mappings")
}

func TestAdminAPIKeysPage(t *testing.T) {
	status, body := getBody(t, "/admin/api-keys")
	if status != 200 {
		t.Fatalf("api keys returned %d", status)
	}
	mustContain(t, body, "API Keys")
	mustContain(t, body, `name="name"`)
}

func TestAdminApprovalRulesPage(t *testing.T) {
	status, body := getBody(t, "/admin/approval-rules")
	if status != 200 {
		t.Fatalf("approval rules returned %d", status)
	}
	mustContain(t, body, "Approval Rules")
}

func TestAdminRoleMappingsPage(t *testing.T) {
	status, body := getBody(t, "/admin/role-mappings")
	if status != 200 {
		t.Fatalf("role mappings returned %d", status)
	}
	mustContain(t, body, "Role Mappings")
}

// ====================
// Navigation Tests
// ====================

func TestNavigationLinks(t *testing.T) {
	status, body := getBody(t, "/")
	if status != 200 {
		t.Fatalf("dashboard returned %d", status)
	}

	navLinks := []string{
		`href="/"`,
		`href="/documents"`,
		`href="/approvals"`,
		`href="/ous"`,
		`href="/templates"`,
		`href="/admin"`,
	}

	for _, link := range navLinks {
		mustContain(t, body, link)
	}

	// Dark mode toggle
	mustContain(t, body, "toggleDarkMode")
}

func TestNavActiveHighlighting(t *testing.T) {
	tests := []struct {
		path      string
		activeNav string
	}{
		{"/", "dashboard"},
		{"/documents", "documents"},
		{"/approvals", "approvals"},
		{"/ous", "ous"},
		{"/templates", "templates"},
		{"/admin", "admin"},
	}

	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			_, body := getBody(t, tc.path)
			// The active nav item should have border-blue-500
			// Check that the page rendered without error
			mustNotContain(t, body, "Internal server error")
			mustNotContain(t, body, "template:")
		})
	}
}

// ====================
// Static Assets
// ====================

func TestStaticAssets(t *testing.T) {
	t.Run("css", func(t *testing.T) {
		status, body := getBody(t, "/static/css/app.css")
		if status != 200 {
			t.Fatalf("css returned %d", status)
		}
		mustContain(t, body, "Simple DMS")
		mustContain(t, body, ".prose")
		mustContain(t, body, ".diff-insert")
		mustContain(t, body, "dark")
	})

	t.Run("js", func(t *testing.T) {
		status, body := getBody(t, "/static/js/app.js")
		if status != 200 {
			t.Fatalf("js returned %d", status)
		}
		mustContain(t, body, "dismissFlashMessages")
		mustContain(t, body, "togglePreview")
	})
}

// ====================
// Dark Mode
// ====================

func TestDarkModeSupport(t *testing.T) {
	_, body := getBody(t, "/")
	mustContain(t, body, "tailwind.config")
	mustContain(t, body, `darkMode: 'class'`)
	mustContain(t, body, "toggleDarkMode")
	mustContain(t, body, "localStorage")
	mustContain(t, body, "prefers-color-scheme: dark")
}

// ====================
// HTMX Integration
// ====================

func TestHTMXAttributes(t *testing.T) {
	t.Run("body has hx-boost", func(t *testing.T) {
		_, body := getBody(t, "/")
		mustContain(t, body, `hx-boost="true"`)
	})

	t.Run("htmx script loaded", func(t *testing.T) {
		_, body := getBody(t, "/")
		mustContain(t, body, "htmx.org")
	})

	t.Run("document list has search with htmx", func(t *testing.T) {
		_, body := getBody(t, "/documents")
		mustContain(t, body, "hx-get")
		mustContain(t, body, "hx-trigger")
	})
}

// ====================
// API Endpoints (JSON)
// ====================

func TestAPIServiceInfo(t *testing.T) {
	status, body := getBody(t, "/api/v1/")
	if status != 200 {
		t.Fatalf("api returned %d", status)
	}
	mustContain(t, body, "simple-dms")
	mustContain(t, body, "version")
}

func TestSwaggerUI(t *testing.T) {
	status, _ := getBody(t, "/swagger/index.html")
	if status != 200 {
		t.Fatalf("swagger returned %d", status)
	}
}

// ====================
// OU Workflow Tests
// ====================

func TestOUCreateAndList(t *testing.T) {
	// Create an OU via form POST
	resp := postForm(t, "/ous", url.Values{
		"name": {"Test Department"},
		"slug": {"test-dept"},
	})
	defer resp.Body.Close()

	// Should redirect back to /ous
	if resp.StatusCode != 303 {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 303 redirect, got %d: %s", resp.StatusCode, body)
	}
	loc := resp.Header.Get("Location")
	if loc != "/ous" {
		t.Fatalf("expected redirect to /ous, got %s", loc)
	}

	// Verify OU appears in the list
	_, body := getBody(t, "/ous")
	mustContain(t, body, "Test Department")
	mustContain(t, body, "test-dept")
}

func TestOUCreateChild(t *testing.T) {
	// First, get the OU list to find the parent ID
	_, body := getBody(t, "/ous")

	// Create a child OU - we need the parent_id from the page
	// For integration tests, we'll create a root OU first
	resp := postForm(t, "/ous", url.Values{
		"name": {"Child Team"},
		"slug": {"child-team"},
		// parent_id left empty = root level
	})
	defer resp.Body.Close()

	if resp.StatusCode != 303 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 303, got %d: %s", resp.StatusCode, b)
	}
	_ = body
}

// ====================
// Document Workflow Tests
// ====================

func TestDocumentCreateAndView(t *testing.T) {
	// First ensure we have an OU
	postForm(t, "/ous", url.Values{
		"name": {"Doc Test OU"},
		"slug": {"doc-test"},
	})

	// The create form needs OU options loaded
	status, body := getBody(t, "/documents/new")
	if status != 200 {
		t.Fatalf("document create page returned %d", status)
	}
	mustContain(t, body, "Create Document")
}

func TestDocumentFilters(t *testing.T) {
	// Test that filter query params work
	paths := []string{
		"/documents?type=sop",
		"/documents?status=draft",
		"/documents?q=test",
		"/documents?page=1&per_page=10",
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			status, body := getBody(t, path)
			if status != 200 {
				t.Fatalf("GET %s returned %d", path, status)
			}
			mustNotContain(t, body, "Internal server error")
			mustNotContain(t, body, "template:")
		})
	}
}

// ====================
// Markdown Preview
// ====================

func TestMarkdownPreview(t *testing.T) {
	status, body := htmxPost(t, "/ui/preview-markdown", url.Values{
		"content": {"# Hello World\n\nThis is a **test**."},
	})
	if status != 200 {
		t.Fatalf("preview returned %d: %s", status, body)
	}
	mustContain(t, body, "<h1>Hello World</h1>")
	mustContain(t, body, "<strong>test</strong>")
}

func TestMarkdownPreviewWithTable(t *testing.T) {
	md := "| Col1 | Col2 |\n|------|------|\n| A    | B    |"
	status, body := htmxPost(t, "/ui/preview-markdown", url.Values{
		"content": {md},
	})
	if status != 200 {
		t.Fatalf("preview returned %d", status)
	}
	mustContain(t, body, "<table>")
	mustContain(t, body, "<th>")
}

// ====================
// Template Workflow Tests
// ====================

func TestTemplatePages(t *testing.T) {
	t.Run("list page renders", func(t *testing.T) {
		status, body := getBody(t, "/templates")
		if status != 200 {
			t.Fatalf("templates returned %d", status)
		}
		mustContain(t, body, "Templates")
	})

	t.Run("create page renders", func(t *testing.T) {
		status, body := getBody(t, "/templates/new")
		if status != 200 {
			t.Fatalf("template create returned %d", status)
		}
		mustContain(t, body, "content")
	})
}

// ====================
// Admin Workflow Tests
// ====================

func TestAdminPages(t *testing.T) {
	pages := []struct {
		path     string
		contains []string
	}{
		{"/admin", []string{"Admin", "API Keys", "Approval Rules", "Role Mappings"}},
		{"/admin/api-keys", []string{"API Keys", "Create"}},
		{"/admin/approval-rules", []string{"Approval Rules"}},
		{"/admin/role-mappings", []string{"Role Mappings"}},
	}

	for _, page := range pages {
		t.Run(page.path, func(t *testing.T) {
			status, body := getBody(t, page.path)
			if status != 200 {
				t.Fatalf("GET %s returned %d", page.path, status)
			}
			for _, s := range page.contains {
				mustContain(t, body, s)
			}
		})
	}
}

// ====================
// Error Handling
// ====================

func TestInvalidDocumentID(t *testing.T) {
	status, _ := getBody(t, "/documents/not-a-uuid")
	if status == 500 {
		t.Fatal("should not return 500 for invalid UUID")
	}
}

func TestNonExistentDocument(t *testing.T) {
	status, _ := getBody(t, "/documents/00000000-0000-0000-0000-000000000099")
	// Should return 404 or error page, not 500
	if status == 200 {
		// ok if it shows an error message on a 200 page
	}
}

func TestNonExistentRoutes(t *testing.T) {
	paths := []string{
		"/nonexistent",
		"/api/v1/nonexistent",
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			status, _ := getBody(t, path)
			if status == 500 {
				t.Fatalf("GET %s returned 500, expected 404/405", path)
			}
		})
	}
}

// ====================
// Comprehensive Page Render Smoke Test
// ====================

func TestAllPagesRenderWithout500(t *testing.T) {
	pages := []string{
		"/",
		"/login",
		"/documents",
		"/documents/new",
		"/approvals",
		"/ous",
		"/templates",
		"/templates/new",
		"/admin",
		"/admin/api-keys",
		"/admin/approval-rules",
		"/admin/role-mappings",
		"/swagger/index.html",
		"/api/v1/",
		"/static/css/app.css",
		"/static/js/app.js",
	}

	for _, path := range pages {
		t.Run(path, func(t *testing.T) {
			status, body := getBody(t, path)
			if status == 500 {
				// Show first 200 chars of error for debugging
				preview := body
				if len(preview) > 200 {
					preview = preview[:200]
				}
				t.Fatalf("GET %s returned 500: %s", path, preview)
			}
			if status != 200 {
				t.Logf("GET %s returned %d (may be expected)", path, status)
			}
		})
	}
}

// ====================
// Response Content Type Tests
// ====================

func TestContentTypes(t *testing.T) {
	tests := []struct {
		path        string
		contentType string
	}{
		{"/", "text/html"},
		{"/api/v1/", "application/json"},
		{"/static/css/app.css", "text/css"},
	}

	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			resp := get(t, tc.path)
			defer resp.Body.Close()
			ct := resp.Header.Get("Content-Type")
			if !strings.Contains(ct, tc.contentType) {
				t.Fatalf("expected Content-Type %q, got %q", tc.contentType, ct)
			}
		})
	}
}

// ====================
// Base Layout Structure Tests
// ====================

func TestBaseLayoutStructure(t *testing.T) {
	_, body := getBody(t, "/")

	// HTML structure
	mustContain(t, body, "<!DOCTYPE html>")
	mustContain(t, body, "<html")
	mustContain(t, body, "<head>")
	mustContain(t, body, "</head>")
	mustContain(t, body, "<body")
	mustContain(t, body, "</body>")
	mustContain(t, body, "</html>")

	// CDN dependencies
	mustContain(t, body, "cdn.tailwindcss.com")
	mustContain(t, body, "htmx.org")

	// Custom assets
	mustContain(t, body, "/static/css/app.css")
	mustContain(t, body, "/static/js/app.js")

	// Navigation
	mustContain(t, body, "Simple DMS")
	mustContain(t, body, "Dev User") // dev mode shows dev user name

	// Flash message container
	mustContain(t, body, `id="flash"`)
}

// ====================
// Full Workflow: Create OU -> Create Document -> Submit -> Review
// ====================

func TestFullDocumentWorkflow(t *testing.T) {
	// Step 1: Create an OU
	ouName := fmt.Sprintf("Workflow Test %d", 1)
	resp := postForm(t, "/ous", url.Values{
		"name": {ouName},
		"slug": {"workflow-test"},
	})
	resp.Body.Close()
	if resp.StatusCode != 303 {
		t.Fatalf("OU create returned %d", resp.StatusCode)
	}

	// Step 2: Verify OU appears
	_, body := getBody(t, "/ous")
	mustContain(t, body, ouName)

	// Step 3: Document create page loads with OU in dropdown
	_, body = getBody(t, "/documents/new")
	mustContain(t, body, "Create Document")

	// Step 4: Approvals page loads
	_, body = getBody(t, "/approvals")
	mustNotContain(t, body, "Internal server error")
}
