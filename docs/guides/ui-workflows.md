# Web UI Workflows

The Simple DMS web interface is designed for non-technical users to manage QMS documents. It is served from the same Go binary at the root URL (`/`).

## Authentication

When OIDC is configured, users sign in via the `/login` page which redirects to the SSO provider. In development mode (default), a dev user with full access is automatically used.

## Dashboard

**URL:** `/`

The dashboard provides an at-a-glance overview:

- **Stats Cards** - Total documents, pending approvals, approved count, draft count
- **Recent Documents** - The 5 most recently updated documents with quick links
- **Pending Approvals** - Documents awaiting your review (based on your OIDC group memberships)

## Document Management

### Browsing Documents

**URL:** `/documents`

The documents page provides a searchable, filterable list of documents you have access to (based on your OU roles and document visibility):

- **Search** - Type in the search box to filter by title (searches as you type with 300ms debounce)
- **Filter by OU** - Select an organizational unit from the dropdown
- **Filter by Type** - SOP, Runbook, DR, or Policy
- **Filter by Status** - Draft, In Review, Approved, Superseded, Archived
- **Pagination** - Navigate through results with Previous/Next controls

All filters update the list dynamically without a full page reload (powered by HTMX).

### Viewing a Document

**URL:** `/documents/{id}`

The document view page has two columns:

**Main Content (left):**
- Document title
- Rendered markdown content with full formatting (tables, code blocks, lists, etc.)

**Sidebar (right):**
- Document number (e.g., `SOP-ENG-001`)
- Document type and status badge
- Organizational unit
- Created by and dates
- **Version History** - List of all versions with version number, date, and change notes. Click any version to view that specific version.
- **Action Buttons** (context-dependent):
  - **Edit** - Available when document is in `draft` status
  - **Submit for Review** - Available when document is in `draft` status
  - **Approve / Reject** - Available when document is `in_review` and you have approver permissions

### Creating a Document

**URL:** `/documents/new`

1. Enter a **title** for the document
2. Select the **document type** (SOP, Runbook, DR, Policy)
3. Select the **organizational unit** where the document belongs
4. Set the **visibility**:
   - **Private** (default) - Only users with a role in this OU can see the document
   - **Restricted** - OU users + specific groups you list can see it
   - **Internal** - All authenticated DMS users can read it (e.g., handbooks)
5. Optionally select a **template** to pre-populate the content (templates may be OU-specific or global)
6. Write or edit the document content in **markdown** using the editor
7. Use the **Write/Preview** tabs to toggle between editing and seeing the rendered output
8. Click **Create Document**

The system automatically generates a document number (e.g., `SOP-ENG-001`) based on the type and OU.

### Editing a Document

**URL:** `/documents/{id}/edit`

1. The existing content is loaded into the markdown editor
2. Make your changes
3. Add a **change note** describing what you changed (required)
4. Click **Save Changes**

Each save creates a new version. Previous versions are never overwritten.

### Markdown Preview

While editing, the preview pane updates automatically as you type (with a 500ms debounce). The preview renders the full markdown including:
- Headings, paragraphs, lists
- Tables (GFM syntax)
- Code blocks with syntax highlighting
- Blockquotes, horizontal rules
- Links and images

## Approval Workflow

### Submitting for Review

From a document in `draft` status:

1. Navigate to the document view page
2. Click **Submit for Review**
3. Confirm the submission

The document status changes to `in_review`. Approvers in the relevant OIDC group will see it in their pending approvals.

### Reviewing a Document

**URL:** `/approvals`

The approvals page lists all documents pending your review (based on your group memberships and the approval rules configured for each OU).

For each pending approval, click **Review** to open the review page.

### Approval Review Page

**URL:** `/approvals/{document_id}`

The review page has two tabs:

**Changes (Diff) Tab:**
- Shows a unified diff between the current version and the previous approved version
- Added lines highlighted in green, removed lines in red
- Line numbers on both sides
- Summary showing total additions and deletions

**Full Document Tab:**
- Shows the complete rendered markdown document

**At the bottom:**
- **Comment** text area - Add feedback or notes about your decision
- **Approve** button (green) - Approves the document
- **Reject** button (red) - Rejects the document and returns it to `draft` status

### Approval Rules

The number of approvals required and which OIDC groups can approve are configured per OU and document type in **Admin > Approval Rules**.

When enough approvals are received (meeting the minimum threshold), the document automatically transitions to `approved` status.

If any reviewer rejects, the document returns to `draft` for revisions.

## Organization Units

**URL:** `/ous`

The OU browser displays a hierarchical tree of organizational units:

- **Expand/Collapse** - Click the arrow icon to lazy-load child OUs
- **Create OU** - Click "Create OU" button, enter name, slug, and optional parent
- **Edit** - Hover over an OU to reveal the Edit link
- **Delete** - Hover to reveal Delete (only works if the OU has no documents or children)

OUs determine:
- Where documents are organized
- Which approval rules apply
- Which user groups have what roles (via group-to-role mappings)
- Which templates are available (templates can be OU-scoped or global)
- Who can see private documents (only users with a role in the OU)

## Templates

**URL:** `/templates`

Templates provide starting content for new documents:

- **List** - View all templates, filterable by document type
- **Create** - Write a new template in markdown with a name, document type, and optional OU scope
- **OU Scoping** - Templates can be global (available everywhere) or scoped to a specific OU
- **Default** - Mark one template as the default for each document type (per OU or global)
- **Edit** - Update template content (creates a new template version)
- **Delete** - Remove a template

When creating a new document, users see templates available for the selected OU (OU-specific templates plus global templates).

## Admin Pages

**URL:** `/admin`

### API Keys (`/admin/api-keys`)

Manage API keys for service accounts (Claude, CI/CD, etc.):

- **Create** - Generate a new key with a name, user association, and scopes
- **View** - See key prefix, associated user, scopes, expiry date
- **Revoke** - Permanently disable a key

The raw key value is only shown once at creation time.

### Approval Rules (`/admin/approval-rules`)

Configure who can approve what:

- **OU** - Which organizational unit this rule applies to
- **Document Type** - Which document types (SOP, Runbook, etc.)
- **Min Approvals** - How many approvals are required
- **Approver Group** - The OIDC group whose members can approve

### Role Mappings (`/admin/role-mappings`)

Map OIDC groups to DMS roles:

- **Group** - The OIDC group name (e.g., `engineering-editors`)
- **Role** - viewer, editor, approver, or admin
- **OU Scope** - Apply to a specific OU or globally

## Dark Mode

Click the moon/sun icon in the top navigation bar to toggle dark mode. The preference is saved to your browser and persists across sessions. The system also respects your OS-level dark mode preference on first visit.
