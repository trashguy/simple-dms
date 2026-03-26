package ui

import (
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/trashguy/simple-dms/web"
)

type Renderer struct {
	templates map[string]*template.Template
	funcMap   template.FuncMap
}

func NewRenderer() (*Renderer, error) {
	r := &Renderer{
		templates: make(map[string]*template.Template),
	}
	r.funcMap = template.FuncMap{
		"markdown":     RenderMarkdown,
		"formatDate":   formatDate,
		"formatRelative": formatRelative,
		"statusColor":  statusColor,
		"typeLabel":    typeLabel,
		"upper":        strings.ToUpper,
		"lower":        strings.ToLower,
		"title":        func(s string) string { if len(s) == 0 { return s }; return strings.ToUpper(s[:1]) + s[1:] },
		"truncate":     truncate,
		"add":          func(a, b int) int { return a + b },
		"sub":          func(a, b int) int { return a - b },
		"seq":          seq,
		"dict": func(values ...any) map[string]any {
			m := make(map[string]any)
			for i := 0; i < len(values)-1; i += 2 {
				key, _ := values[i].(string)
				m[key] = values[i+1]
			}
			return m
		},
		"join": strings.Join,
	}

	if err := r.parseTemplates(); err != nil {
		return nil, err
	}

	return r, nil
}

func (r *Renderer) parseTemplates() error {
	tmplFS, err := fs.Sub(web.EmbeddedFS, "templates")
	if err != nil {
		return fmt.Errorf("getting templates sub fs: %w", err)
	}

	// Parse layout and partials as the base
	layoutFiles := []string{
		"layouts/base.html",
		"partials/nav.html",
		"partials/flash.html",
		"partials/pagination.html",
		"partials/status_badge.html",
	}

	// Parse each page template with the layout
	pageTemplates := []struct {
		name string
		file string
	}{
		{"dashboard", "pages/dashboard.html"},
		{"documents/list", "pages/documents/list.html"},
		{"documents/view", "pages/documents/view.html"},
		{"documents/form", "pages/documents/form.html"},
		{"approvals/list", "pages/approvals/list.html"},
		{"approvals/review", "pages/approvals/review.html"},
		{"ous/tree", "pages/ous/tree.html"},
		{"ous/form", "pages/ous/form.html"},
		{"templates/list", "pages/templates/list.html"},
		{"templates/form", "pages/templates/form.html"},
		{"admin/index", "pages/admin/index.html"},
		{"admin/api_keys", "pages/admin/api_keys.html"},
		{"admin/approval_rules", "pages/admin/approval_rules.html"},
		{"admin/role_mappings", "pages/admin/role_mappings.html"},
	}

	for _, pt := range pageTemplates {
		files := make([]string, 0, len(layoutFiles)+1)
		files = append(files, layoutFiles...)
		files = append(files, pt.file)

		t, err := template.New("").Funcs(r.funcMap).ParseFS(tmplFS, files...)
		if err != nil {
			return fmt.Errorf("parsing template %s: %w", pt.name, err)
		}
		r.templates[pt.name] = t
	}

	// Parse standalone templates (no layout)
	standaloneTemplates := []struct {
		name string
		file string
	}{
		{"login", "pages/auth/login.html"},
	}

	for _, st := range standaloneTemplates {
		t, err := template.New(st.name).Funcs(r.funcMap).ParseFS(tmplFS, st.file)
		if err != nil {
			return fmt.Errorf("parsing standalone template %s: %w", st.name, err)
		}
		r.templates[st.name] = t
	}

	// Parse fragment templates
	fragmentTemplates := []struct {
		name string
		file string
	}{
		{"fragment/document_table_rows", "fragments/document_table_rows.html"},
		{"fragment/approval_list_items", "fragments/approval_list_items.html"},
		{"fragment/version_history", "fragments/version_history.html"},
		{"fragment/diff_content", "fragments/diff_content.html"},
		{"fragment/ou_children", "fragments/ou_children.html"},
		{"fragment/markdown_preview", "fragments/markdown_preview.html"},
	}

	for _, ft := range fragmentTemplates {
		t, err := template.New(ft.name).Funcs(r.funcMap).ParseFS(tmplFS, ft.file)
		if err != nil {
			return fmt.Errorf("parsing fragment %s: %w", ft.name, err)
		}
		r.templates[ft.name] = t
	}

	return nil
}

func (r *Renderer) Render(w http.ResponseWriter, name string, data PageData) {
	t, ok := r.templates[name]
	if !ok {
		http.Error(w, fmt.Sprintf("template %q not found", name), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.ExecuteTemplate(w, "base", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (r *Renderer) RenderStandalone(w http.ResponseWriter, name string, data any) {
	t, ok := r.templates[name]
	if !ok {
		http.Error(w, fmt.Sprintf("template %q not found", name), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// ParseFS creates templates named by filename; find the first non-root template
	templates := t.Templates()
	for _, tmpl := range templates {
		if tmpl.Name() != name && tmpl.Name() != "" {
			if err := tmpl.Execute(w, data); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
			return
		}
	}
	if err := t.Execute(w, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (r *Renderer) RenderFragment(w http.ResponseWriter, name string, data any) {
	t, ok := r.templates["fragment/"+name]
	if !ok {
		http.Error(w, fmt.Sprintf("fragment %q not found", name), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// ParseFS creates templates named by filename; execute the file template
	templates := t.Templates()
	for _, tmpl := range templates {
		if tmpl.Name() != "fragment/"+name && tmpl.Name() != "" {
			if err := tmpl.Execute(w, data); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
			return
		}
	}
	if err := t.Execute(w, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// Template helper functions

func formatDate(v any) string {
	t := toTime(v)
	if t.IsZero() {
		if s, ok := v.(string); ok { return s }
		return ""
	}
	return t.Format("Jan 2, 2006")
}

func formatRelative(v any) string {
	t := toTime(v)
	if t.IsZero() {
		if s, ok := v.(string); ok { return s }
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		m := int(d.Minutes())
		if m == 1 {
			return "1 minute ago"
		}
		return fmt.Sprintf("%d minutes ago", m)
	case d < 24*time.Hour:
		h := int(d.Hours())
		if h == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", h)
	case d < 30*24*time.Hour:
		days := int(d.Hours() / 24)
		if days == 1 {
			return "yesterday"
		}
		return fmt.Sprintf("%d days ago", days)
	default:
		return t.Format("Jan 2, 2006")
	}
}

func statusColor(status string) string {
	switch status {
	case "draft":
		return "bg-gray-100 text-gray-700"
	case "in_review":
		return "bg-yellow-100 text-yellow-800"
	case "approved":
		return "bg-green-100 text-green-800"
	case "superseded":
		return "bg-blue-100 text-blue-700"
	case "archived":
		return "bg-gray-200 text-gray-600"
	default:
		return "bg-gray-100 text-gray-700"
	}
}

func typeLabel(t string) string {
	switch t {
	case "sop":
		return "SOP"
	case "runbook":
		return "Runbook"
	case "dr":
		return "Disaster Recovery"
	case "policy":
		return "Policy"
	default:
		return strings.ToUpper(t)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func seq(start, end int) []int {
	s := make([]int, 0, end-start+1)
	for i := start; i <= end; i++ {
		s = append(s, i)
	}
	return s
}

func toTime(v any) time.Time {
	switch t := v.(type) {
	case time.Time:
		return t
	case *time.Time:
		if t != nil {
			return *t
		}
	case string:
		if parsed, err := time.Parse(time.RFC3339, t); err == nil {
			return parsed
		}
		if parsed, err := time.Parse("2006-01-02", t); err == nil {
			return parsed
		}
	}
	return time.Time{}
}
