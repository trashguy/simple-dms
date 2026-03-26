package ui

import (
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trashguy/simple-dms/internal/config"
	"github.com/trashguy/simple-dms/internal/middleware"
	"github.com/trashguy/simple-dms/internal/repository"
	"github.com/trashguy/simple-dms/internal/service"
	"github.com/trashguy/simple-dms/web"
)

type Handler struct {
	docSvc       *service.DocumentService
	templateSvc  *service.TemplateService
	approvalSvc  *service.ApprovalService
	ouRepo       *repository.OURepository
	versionRepo  *repository.VersionRepository
	approvalRepo *repository.ApprovalRepository
	db           *pgxpool.Pool
	renderer     *Renderer
	logger       *slog.Logger
	jwtCfg       config.JWTConfig
}

func NewHandler(
	docSvc *service.DocumentService,
	templateSvc *service.TemplateService,
	approvalSvc *service.ApprovalService,
	ouRepo *repository.OURepository,
	versionRepo *repository.VersionRepository,
	approvalRepo *repository.ApprovalRepository,
	db *pgxpool.Pool,
	jwtCfg config.JWTConfig,
	logger *slog.Logger,
) (*Handler, error) {
	renderer, err := NewRenderer()
	if err != nil {
		return nil, err
	}

	return &Handler{
		docSvc:       docSvc,
		templateSvc:  templateSvc,
		approvalSvc:  approvalSvc,
		ouRepo:       ouRepo,
		versionRepo:  versionRepo,
		approvalRepo: approvalRepo,
		db:           db,
		renderer:     renderer,
		logger:       logger,
		jwtCfg:       jwtCfg,
	}, nil
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	// Static files
	staticFS, _ := fs.Sub(web.EmbeddedFS, "static")
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))

	// Login (no auth)
	r.Get("/login", h.LoginPage)

	// All UI routes require session
	r.Group(func(r chi.Router) {
		r.Use(sessionAuth(h.db, h.jwtCfg, h.logger))

		// Dashboard
		r.Get("/", h.Dashboard)

		// Documents
		r.Get("/documents", h.DocumentList)
		r.Get("/documents/new", h.DocumentCreate)
		r.Post("/documents", h.DocumentStore)
		r.Get("/documents/{id}", h.DocumentView)
		r.Get("/documents/{id}/edit", h.DocumentEdit)
		r.Post("/documents/{id}", h.DocumentUpdate)
		r.Post("/documents/{id}/submit-for-review", h.DocumentSubmitForReview)
		r.Post("/documents/{id}/approve", h.DocumentApprove)
		r.Post("/documents/{id}/reject", h.DocumentReject)
		r.Get("/documents/{id}/diff-view", h.DocumentDiffView)
		r.Get("/documents/{id}/versions-panel", h.DocumentVersionsPanel)

		// HTMX utility
		r.Post("/ui/preview-markdown", h.PreviewMarkdown)

		// Approvals
		r.Get("/approvals", h.ApprovalList)
		r.Get("/approvals/{id}", h.ApprovalReview)

		// OUs
		r.Get("/ous", h.OUBrowser)
		r.Post("/ous", h.OUCreate)
		r.Get("/ous/{id}/children", h.OUChildren)
		r.Put("/ous/{id}", h.OUUpdate)
		r.Delete("/ous/{id}", h.OUDelete)

		// Templates
		r.Get("/templates", h.TemplateList)
		r.Get("/templates/new", h.TemplateCreatePage)
		r.Post("/templates", h.TemplateStore)
		r.Get("/templates/{id}/edit", h.TemplateEdit)
		r.Post("/templates/{id}", h.TemplateUpdate)
		r.Delete("/templates/{id}", h.TemplateDeleteAction)

		// Admin
		r.Route("/admin", func(r chi.Router) {
			r.Get("/", h.AdminIndex)
			r.Get("/api-keys", h.AdminAPIKeys)
			r.Post("/api-keys", h.AdminCreateAPIKey)
			r.Delete("/api-keys/{id}", h.AdminRevokeAPIKey)
			r.Get("/approval-rules", h.AdminApprovalRules)
			r.Post("/approval-rules", h.AdminCreateRule)
			r.Delete("/approval-rules/{id}", h.AdminDeleteRule)
			r.Get("/role-mappings", h.AdminRoleMappings)
		})
	})
}

func isHTMX(r *http.Request) bool {
	// HX-Request is true for all HTMX requests, but hx-boost requests
	// should get full pages (they swap the entire body).
	// Only return true for non-boosted HTMX requests (explicit hx-get/hx-post).
	return r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Boosted") != "true"
}


func pageData(r *http.Request, title, activeNav string, data any) PageData {
	user := middleware.UserFromContext(r.Context())
	return PageData{
		Title:     title,
		ActiveNav: activeNav,
		User:      user,
		Data:      data,
	}
}
