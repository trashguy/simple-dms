package ui

import "github.com/trashguy/simple-dms/internal/domain"

type PageData struct {
	Title      string
	ActiveNav  string
	User       *domain.User
	Role       domain.Role
	Flash      *FlashMessage
	Data       any
	CSRFToken  string
}

type FlashMessage struct {
	Type    string // success, error, info, warning
	Message string
}

type Breadcrumb struct {
	Label string
	URL   string
}

// Dashboard view model
type DashboardData struct {
	Stats            DashboardStats
	RecentDocs       []DocumentRow
	PendingApprovals []ApprovalRow
}

type DashboardStats struct {
	TotalDocuments   int
	PendingApprovals int
	Approved         int
	Draft            int
}

// Document list view model
type DocumentListData struct {
	Documents      []DocumentRow
	OUs            []OUOption
	Query          string
	SelectedOU     string
	SelectedType   string
	SelectedStatus string
	Page           int
	TotalPages     int
	Pagination     *PaginationData
}

type PaginationData struct {
	Page       int
	TotalPages int
	BaseURL    string
}

type DocumentRow struct {
	ID             string
	DocumentNumber string
	Title          string
	Type           string
	Status         string
	OUName         string
	OUPath         string
	CreatedBy      string
	UpdatedAt      string
}

type OUOption struct {
	ID   string
	Name string
	Path string
}

// Document view model
type DocumentViewData struct {
	Document   DocumentRow
	Content    string
	Versions   []VersionRow
	CanEdit    bool
	CanSubmit  bool
	CanApprove bool
}

type VersionRow struct {
	Number     int
	ChangeNote string
	CreatedBy  string
	CreatedAt  string
	SizeBytes  int64
}

// Document form view model
type DocumentFormData struct {
	IsEdit    bool
	Document  *DocumentRow
	Content   string
	OUs       []OUOption
	Templates []TemplateOption
}

type TemplateOption struct {
	ID   string
	Name string
	Type string
}

// Approval view models
type ApprovalRow struct {
	ID            string
	DocumentID    string
	DocumentTitle string
	DocumentNumber string
	DocumentType  string
	VersionNumber int
	RequestedBy   string
	CreatedAt     string
}

type ApprovalReviewData struct {
	Approval    ApprovalRow
	Document    DocumentRow
	Content     string
	Diff        *DiffViewData
	HasDiff     bool
}

type DiffViewData struct {
	Hunks     []DiffHunkVM
	Additions int
	Deletions int
}

type DiffHunkVM struct {
	Header string
	Lines  []DiffLineVM
}

type DiffLineVM struct {
	OldLineNum *int
	NewLineNum *int
	Op         string
	Content    string
}

// OU view models
type OUTreeData struct {
	OUs []OUTreeNode
}

type OUTreeNode struct {
	ID       string
	Name     string
	Slug     string
	Path     string
	Depth    int
	HasChildren bool
}

type OUFormData struct {
	IsEdit   bool
	OU       *OUTreeNode
	ParentOUs []OUOption
}

// Template view models
type TemplateListData struct {
	Templates []TemplateRow
}

type TemplateRow struct {
	ID           string
	Name         string
	DocumentType string
	Version      int
	IsDefault    bool
	CreatedAt    string
}

type TemplateFormData struct {
	IsEdit   bool
	Template *TemplateRow
	Content  string
}

// Admin view models
type APIKeyRow struct {
	ID        string
	Name      string
	KeyPrefix string
	UserID    string
	Scopes    []string
	ExpiresAt string
	CreatedAt string
}

type ApprovalRuleRow struct {
	ID            string
	OUName        string
	OUID          string
	DocumentType  string
	MinApprovals  int
	ApproverGroup string
}

type RoleMappingRow struct {
	ID    string
	Group string
	Role  string
	OUName string
	OUID  string
}
