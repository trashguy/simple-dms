package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/google/uuid"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/trashguy/simple-dms/internal/domain"
	"github.com/trashguy/simple-dms/internal/middleware"
	"github.com/trashguy/simple-dms/internal/repository"
	"github.com/trashguy/simple-dms/internal/service"
)

type toolHandlers struct {
	docSvc      *service.DocumentService
	templateSvc *service.TemplateService
	approvalSvc *service.ApprovalService
	ouRepo      *repository.OURepository
	versionRepo *repository.VersionRepository
}

func newToolHandlers(
	docSvc *service.DocumentService,
	templateSvc *service.TemplateService,
	approvalSvc *service.ApprovalService,
	ouRepo *repository.OURepository,
	versionRepo *repository.VersionRepository,
) *toolHandlers {
	return &toolHandlers{
		docSvc:      docSvc,
		templateSvc: templateSvc,
		approvalSvc: approvalSvc,
		ouRepo:      ouRepo,
		versionRepo: versionRepo,
	}
}

func (t *toolHandlers) register(srv *server.MCPServer) {
	registerTool(srv, mcp.NewTool("list_documents",
		mcp.WithDescription("Search and list documents in the DMS. Returns document metadata."),
		mcp.WithString("ou_id", mcp.Description("Filter by organizational unit ID")),
		mcp.WithString("type", mcp.Description("Filter by document type: sop, runbook, dr, policy")),
		mcp.WithString("status", mcp.Description("Filter by status: draft, in_review, approved, superseded, archived")),
		mcp.WithString("query", mcp.Description("Search query for document title")),
	), t.listDocuments)

	registerTool(srv, mcp.NewTool("get_document",
		mcp.WithDescription("Get a document's content (markdown) and metadata."),
		mcp.WithString("document_id", mcp.Required(), mcp.Description("Document UUID")),
		mcp.WithString("version", mcp.Description("Version number (defaults to latest)")),
	), t.getDocument)

	registerTool(srv, mcp.NewTool("create_document",
		mcp.WithDescription("Create a new draft document in the DMS."),
		mcp.WithString("title", mcp.Required(), mcp.Description("Document title")),
		mcp.WithString("type", mcp.Required(), mcp.Description("Document type: sop, runbook, dr, policy")),
		mcp.WithString("ou_id", mcp.Required(), mcp.Description("Organizational unit UUID")),
		mcp.WithString("content", mcp.Required(), mcp.Description("Document content in markdown format")),
		mcp.WithString("ou_slug", mcp.Required(), mcp.Description("OU slug for document number generation")),
	), t.createDocument)

	registerTool(srv, mcp.NewTool("update_document",
		mcp.WithDescription("Update a document's content, creating a new version."),
		mcp.WithString("document_id", mcp.Required(), mcp.Description("Document UUID")),
		mcp.WithString("content", mcp.Required(), mcp.Description("New document content in markdown")),
		mcp.WithString("change_note", mcp.Required(), mcp.Description("Description of what changed")),
	), t.updateDocument)

	registerTool(srv, mcp.NewTool("get_diff",
		mcp.WithDescription("Get a diff between two versions of a document."),
		mcp.WithString("document_id", mcp.Required(), mcp.Description("Document UUID")),
		mcp.WithString("from_version", mcp.Required(), mcp.Description("Source version number")),
		mcp.WithString("to_version", mcp.Required(), mcp.Description("Target version number")),
	), t.getDiff)

	registerTool(srv, mcp.NewTool("get_template",
		mcp.WithDescription("Get a document template's content."),
		mcp.WithString("type", mcp.Required(), mcp.Description("Document type: sop, runbook, dr, policy")),
	), t.getTemplate)

	registerTool(srv, mcp.NewTool("submit_for_review",
		mcp.WithDescription("Submit a draft document for approval review."),
		mcp.WithString("document_id", mcp.Required(), mcp.Description("Document UUID")),
	), t.submitForReview)

	registerTool(srv, mcp.NewTool("list_ous",
		mcp.WithDescription("List organizational units in the DMS."),
	), t.listOUs)

	registerTool(srv, mcp.NewTool("get_approval_status",
		mcp.WithDescription("Check the approval status of a document."),
		mcp.WithString("document_id", mcp.Required(), mcp.Description("Document UUID")),
	), t.getApprovalStatus)
}

func (t *toolHandlers) listDocuments(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	filter := repository.DocumentFilter{
		Page:    1,
		PerPage: 20,
	}

	if v, ok := req.GetArguments()["ou_id"].(string); ok && v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return mcp.NewToolResultError("invalid ou_id"), nil
		}
		filter.OUID = &id
	}
	if v, ok := req.GetArguments()["type"].(string); ok && v != "" {
		dt := domain.DocumentType(v)
		filter.Type = &dt
	}
	if v, ok := req.GetArguments()["status"].(string); ok && v != "" {
		ds := domain.DocumentStatus(v)
		filter.Status = &ds
	}
	if v, ok := req.GetArguments()["query"].(string); ok {
		filter.Query = v
	}

	docs, err := t.docSvc.List(ctx, filter)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list documents: %v", err)), nil
	}

	data, _ := json.MarshalIndent(docs, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

func (t *toolHandlers) getDocument(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	docIDStr, _ := req.GetArguments()["document_id"].(string)
	docID, err := uuid.Parse(docIDStr)
	if err != nil {
		return mcp.NewToolResultError("invalid document_id"), nil
	}

	doc, err := t.docSvc.GetByID(ctx, docID)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("document not found: %v", err)), nil
	}

	var content string
	if verStr, ok := req.GetArguments()["version"].(string); ok && verStr != "" {
		verNum, err := strconv.Atoi(verStr)
		if err != nil {
			return mcp.NewToolResultError("invalid version number"), nil
		}
		content, err = t.docSvc.GetVersionContent(ctx, docID, verNum)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("version not found: %v", err)), nil
		}
	} else {
		content, err = t.docSvc.GetContent(ctx, docID)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("failed to get content: %v", err)), nil
		}
	}

	result := map[string]any{
		"id":              doc.ID.String(),
		"document_number": doc.DocumentNumber,
		"title":           doc.Title,
		"type":            doc.Type,
		"status":          doc.Status,
		"current_version": doc.CurrentVersion,
		"content":         content,
	}

	data, _ := json.MarshalIndent(result, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

func (t *toolHandlers) createDocument(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	title, _ := args["title"].(string)
	docType, _ := args["type"].(string)
	ouIDStr, _ := args["ou_id"].(string)
	content, _ := args["content"].(string)
	ouSlug, _ := args["ou_slug"].(string)

	ouID, err := uuid.Parse(ouIDStr)
	if err != nil {
		return mcp.NewToolResultError("invalid ou_id"), nil
	}

	doc, err := t.docSvc.Create(ctx, service.CreateDocumentInput{
		Title:     title,
		Type:      domain.DocumentType(docType),
		OUID:      ouID,
		Content:   content,
		CreatedBy: userIDFromContext(ctx),
		OUSlug:    ouSlug,
	})
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to create document: %v", err)), nil
	}

	result := map[string]any{
		"id":              doc.ID.String(),
		"document_number": doc.DocumentNumber,
		"title":           doc.Title,
		"status":          doc.Status,
		"current_version": doc.CurrentVersion,
	}

	data, _ := json.MarshalIndent(result, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

func (t *toolHandlers) updateDocument(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	docIDStr, _ := args["document_id"].(string)
	content, _ := args["content"].(string)
	changeNote, _ := args["change_note"].(string)

	docID, err := uuid.Parse(docIDStr)
	if err != nil {
		return mcp.NewToolResultError("invalid document_id"), nil
	}

	ver, err := t.docSvc.UpdateContent(ctx, docID, content, changeNote, userIDFromContext(ctx))
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to update: %v", err)), nil
	}

	result := map[string]any{
		"document_id":    docID.String(),
		"version_number": ver.VersionNumber,
		"content_hash":   ver.ContentHash,
		"s3_key":         ver.S3Key,
	}

	data, _ := json.MarshalIndent(result, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

func (t *toolHandlers) getDiff(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	docIDStr, _ := args["document_id"].(string)
	fromStr, _ := args["from_version"].(string)
	toStr, _ := args["to_version"].(string)

	docID, err := uuid.Parse(docIDStr)
	if err != nil {
		return mcp.NewToolResultError("invalid document_id"), nil
	}

	from, err := strconv.Atoi(fromStr)
	if err != nil {
		return mcp.NewToolResultError("invalid from_version"), nil
	}
	to, err := strconv.Atoi(toStr)
	if err != nil {
		return mcp.NewToolResultError("invalid to_version"), nil
	}

	result, err := t.approvalSvc.ComputeDiff(ctx, docID, from, to)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to compute diff: %v", err)), nil
	}

	data, _ := json.MarshalIndent(result, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

func (t *toolHandlers) getTemplate(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	docType, _ := req.GetArguments()["type"].(string)

	content, err := t.templateSvc.GetDefaultContent(ctx, domain.DocumentType(docType))
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("template not found: %v", err)), nil
	}

	return mcp.NewToolResultText(content), nil
}

func (t *toolHandlers) submitForReview(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	docIDStr, _ := req.GetArguments()["document_id"].(string)
	docID, err := uuid.Parse(docIDStr)
	if err != nil {
		return mcp.NewToolResultError("invalid document_id"), nil
	}

	approvalReq, err := t.approvalSvc.SubmitForReview(ctx, docID, userIDFromContext(ctx))
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to submit: %v", err)), nil
	}

	result := map[string]any{
		"approval_id":    approvalReq.ID.String(),
		"document_id":    approvalReq.DocumentID.String(),
		"version_number": approvalReq.VersionNumber,
		"status":         approvalReq.Status,
	}

	data, _ := json.MarshalIndent(result, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

func (t *toolHandlers) listOUs(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	ous, err := t.ouRepo.List(ctx)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list OUs: %v", err)), nil
	}

	data, _ := json.MarshalIndent(ous, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

func (t *toolHandlers) getApprovalStatus(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	docIDStr, _ := req.GetArguments()["document_id"].(string)
	docID, err := uuid.Parse(docIDStr)
	if err != nil {
		return mcp.NewToolResultError("invalid document_id"), nil
	}

	approvalReq, votes, err := t.approvalSvc.GetApproval(ctx, docID)
	if err != nil {
		return mcp.NewToolResultError("no active approval request"), nil
	}

	result := map[string]any{
		"approval_id":    approvalReq.ID.String(),
		"document_id":    approvalReq.DocumentID.String(),
		"version_number": approvalReq.VersionNumber,
		"status":         approvalReq.Status,
		"diff_from_ver":  approvalReq.DiffFromVer,
		"votes":          votes,
	}

	data, _ := json.MarshalIndent(result, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

func userIDFromContext(ctx context.Context) uuid.UUID {
	user := middleware.UserFromContext(ctx)
	if user != nil {
		return user.ID
	}
	return uuid.Nil
}
