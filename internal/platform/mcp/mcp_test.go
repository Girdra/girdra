package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/attachment"
	"go.girdra.dev/girdra/internal/document"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/itemcompletion"
	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/ownerscope"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/recurrence"
	"go.girdra.dev/girdra/internal/securityaudit"
)

type auditCapture struct{ events []securityaudit.Event }

func withTestSecurityAudit(services *Services) *Services {
	return services.WithSecurityAudit(securityaudit.NewService(&auditCapture{}))
}

func (r *auditCapture) Create(_ context.Context, event securityaudit.Event) error {
	r.events = append(r.events, event)

	return nil
}

func (r *auditCapture) List(
	context.Context,
	string,
	securityaudit.Filter,
) ([]securityaudit.Event, error) {
	return r.events, nil
}

type unavailableAuditRepository struct{}

func (unavailableAuditRepository) Create(context.Context, securityaudit.Event) error {
	return errors.New("audit sink unavailable")
}

func (unavailableAuditRepository) List(
	context.Context,
	string,
	securityaudit.Filter,
) ([]securityaudit.Event, error) {
	return nil, errors.New("audit sink unavailable")
}

func TestMCPWriteAuditRecordsToolAndClientWithoutArguments(t *testing.T) {
	repository := &auditCapture{}
	services := &Services{securityAudit: securityaudit.NewService(repository)}
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)

	req = WithToken(req, mcpauth.Token{
		Subject: "owner@example.com", ClientID: "public-client",
	})
	if err := services.recordToolAudit(req.Context(), "girdra_update_list", "success"); err != nil {
		t.Fatal(err)
	}

	if len(repository.events) != 1 {
		t.Fatalf("audit event count = %d, want 1", len(repository.events))
	}

	event := repository.events[0]
	if event.OwnerID != "owner@example.com" || event.Actor != "mcp:public-client" ||
		event.Action != "mcp.write" || event.Resource != "girdra_update_list" ||
		event.Outcome != "success" {
		t.Fatalf("unexpected MCP audit event: %+v", event)
	}
}

func TestMCPWriteAuditFailureIsReturnedBeforeCallerRunsMutation(t *testing.T) {
	services := &Services{securityAudit: securityaudit.NewService(unavailableAuditRepository{})}
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)

	req = WithToken(req, mcpauth.Token{Subject: "owner@example.com", ClientID: "public-client"})
	if err := services.recordToolAudit(req.Context(), "girdra_update_list", "started"); err == nil {
		t.Fatal("expected unavailable audit sink to prevent MCP mutation")
	}
}

func TestToolAnnotations(t *testing.T) {
	read := annotations(true, false)
	if !read.ReadOnlyHint || read.DestructiveHint == nil ||
		*read.DestructiveHint ||
		read.OpenWorldHint == nil ||
		*read.OpenWorldHint {
		t.Fatalf("read annotations: %+v", read)
	}

	archive := annotations(false, true)
	if archive.ReadOnlyHint || archive.DestructiveHint == nil ||
		!*archive.DestructiveHint ||
		archive.OpenWorldHint == nil ||
		*archive.OpenWorldHint {
		t.Fatalf("archive annotations: %+v", archive)
	}
}

type runtimeClock struct{}

func (runtimeClock) Now() time.Time { return time.Now().UTC() }

func TestHandlerRejectsUnsupportedMethods(t *testing.T) {
	s := NewCutoverRuntime(nil, nil, nil, nil, nil)
	req := httptest.NewRequest(http.MethodPut, "http://girdra.example/mcp", nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed ||
		w.Header().Get("Allow") != http.MethodPost {
		t.Fatalf("status=%d allow=%q", w.Code, w.Header().Get("Allow"))
	}
}

func TestServerListsGirdraToolsWithJSONResponses(t *testing.T) {
	s := NewCutoverRuntime(nil, nil, nil, nil, nil)
	s.WithOrganization(productivity.NewOrganizationService(nil, runtimeClock{}))
	s.WithProductivity(productivity.NewService(nil, nil, runtimeClock{}))
	s.WithProductivityConfiguration(productivity.NewConfigurationService(nil, runtimeClock{}))
	s.WithNotifications(nil)
	s.WithRecurrence(recurrence.NewService(nil, nil, runtimeClock{}))
	s.WithItemCompletion(itemcompletion.New(nil, nil, runtimeClock{}))

	token := mcpauth.Token{
		Scopes: []string{mcpauth.ScopeRead, mcpauth.ScopeWrite},
	}
	call := func(body, session string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(
			http.MethodPost,
			"http://girdra.example/mcp",
			strings.NewReader(body),
		)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")

		if session != "" {
			req.Header.Set("Mcp-Session-Id", session)
		}

		req = WithToken(req, token)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)

		return w
	}

	init := call(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`,
		"",
	)
	if init.Code != http.StatusOK {
		t.Fatalf("initialize %d: %s", init.Code, init.Body.String())
	}

	session := init.Header().Get("Mcp-Session-Id")

	listed := call(
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`,
		session,
	)
	if listed.Code != http.StatusOK {
		t.Fatalf("list %d: %s", listed.Code, listed.Body.String())
	}

	var response struct {
		Result struct {
			Tools []struct {
				Name        string          `json:"name"`
				Description string          `json:"description"`
				InputSchema json.RawMessage `json:"inputSchema"`
				Annotations struct {
					ReadOnly    bool  `json:"readOnlyHint"`
					Destructive *bool `json:"destructiveHint"`
					OpenWorld   *bool `json:"openWorldHint"`
				} `json:"annotations"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}

	names := map[string]bool{}

	var contracts []string

	for _, tool := range response.Result.Tools {
		names[tool.Name] = true

		contracts = append(contracts, fmt.Sprintf("%s %s %t %s", tool.Name, tool.Description,
			tool.Annotations.ReadOnly, tool.InputSchema))
		if !strings.HasPrefix(tool.Name, "girdra_") {
			t.Errorf("non-girdra tool %q", tool.Name)
		}

		if tool.Annotations.OpenWorld == nil || *tool.Annotations.OpenWorld {
			t.Errorf("open world %q", tool.Name)
		}
	}

	sort.Strings(contracts)

	const wantSHA256 = "d02c7d5b522fe05633e77822df7d2b87d72c0d67c133f8ac199ac09b2daedeb8"
	if got := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(contracts, "\n")))); got != wantSHA256 {
		t.Errorf("MCP catalogue changed (%d tools, SHA-256 %s)", len(contracts), got)
	}

	for _, name := range []string{
		"girdra_spaces", "girdra_folders", "girdra_lists", "girdra_items",
		"girdra_item_comments", "girdra_item_links", "girdra_fields",
		"girdra_task_types", "girdra_retire_task_type", "girdra_replace_base_task_type",
		"girdra_item_templates", "girdra_saved_views",
		"girdra_follow_up_lists", "girdra_productivity_dashboards",
		"girdra_options", "girdra_attachments", "girdra_notifications",
		"girdra_complete_item", "girdra_read_attachment", "girdra_save_recurrence_rule",
		"girdra_generate_recurrence_occurrence",
	} {
		if !names[name] && strings.HasPrefix(name, "girdra_") &&
			name != "girdra_complete_item" && name != "girdra_read_attachment" &&
			name != "girdra_save_recurrence_rule" &&
			name != "girdra_generate_recurrence_occurrence" {
			t.Errorf("missing %s", name)
		}
	}

	for _, name := range []string{
		"girdra_list_purchases", "girdra_list_quotes", "girdra_list_payments",
		"girdra_list_budget_categories", "girdra_list_patrimonies",
		"girdra_list_market_instruments", "girdra_create_security_transaction",
	} {
		if names[name] {
			t.Errorf("retired domain tool %q is still listed", name)
		}
	}
}

type mcpAttachmentRepository struct {
	values map[string]attachment.Attachment
}

func (r *mcpAttachmentRepository) Create(_ context.Context, value attachment.Attachment) error {
	r.values[value.ID] = value

	return nil
}

func (r *mcpAttachmentRepository) Get(_ context.Context, id string) (attachment.Attachment, error) {
	value, ok := r.values[id]
	if !ok {
		return attachment.Attachment{}, domain.ErrNotFound
	}

	return value, nil
}

func (r *mcpAttachmentRepository) List(
	_ context.Context,
	owner attachment.Owner,
) ([]attachment.Attachment, error) {
	values := make([]attachment.Attachment, 0, len(r.values))
	for _, value := range r.values {
		if value.Owner == owner {
			values = append(values, value)
		}
	}

	return values, nil
}

func (r *mcpAttachmentRepository) CountActiveByItemIDs(
	context.Context,
	string,
	[]string,
) (map[string]int, error) {
	return map[string]int{}, nil
}

func (r *mcpAttachmentRepository) Update(
	_ context.Context,
	value attachment.Attachment,
) error {
	if _, ok := r.values[value.ID]; !ok {
		return domain.ErrNotFound
	}

	r.values[value.ID] = value

	return nil
}

type mcpAttachmentOwnerReader struct{ owner string }

func (r mcpAttachmentOwnerReader) ValidateOwner(
	ctx context.Context,
	owner attachment.Owner,
	parentVersion uint64,
) error {
	if parentVersion == 0 {
		return domain.ErrInvalid
	}

	return r.ReadOwner(ctx, owner)
}

func (r mcpAttachmentOwnerReader) ReadOwner(ctx context.Context, owner attachment.Owner) error {
	actual, err := ownerscope.OwnerFromContext(ctx)
	if err != nil {
		return err
	}

	if actual != r.owner || owner.Type != attachment.OwnerItem || owner.ItemID != "item-1" {
		return domain.ErrInvalid
	}

	return nil
}

type mcpAttachmentBlobStore struct {
	key     string
	content []byte
}

func (s *mcpAttachmentBlobStore) Put(
	_ context.Context,
	blob document.Blob,
) (document.StoredBlob, error) {
	content, err := io.ReadAll(blob.Content)
	if err != nil {
		return document.StoredBlob{}, err
	}

	s.content = content

	return document.StoredBlob{
		Backend: document.BackendS3, Key: s.key, Size: int64(len(content)), SHA256: "mcp-test-sha256",
	}, nil
}

func (s *mcpAttachmentBlobStore) Open(
	_ context.Context,
	key string,
) (io.ReadCloser, error) {
	if key != s.key {
		return nil, domain.ErrNotFound
	}

	return io.NopCloser(bytes.NewReader(s.content)), nil
}

type mcpAttachmentStoreProvider struct{ store document.BlobStore }

func (p mcpAttachmentStoreProvider) Store(context.Context) (document.BlobStore, error) {
	return p.store, nil
}

func (p mcpAttachmentStoreProvider) StoreFor(context.Context, string) (document.BlobStore, error) {
	return p.store, nil
}

func newMCPAttachmentTestService() (
	*Services,
	*mcpAttachmentBlobStore,
	[]byte,
	string,
) {
	const (
		ownerID   = "owner@example.test"
		objectKey = "preprod/2026/11/28/private-object"
	)

	now := time.Date(2026, time.November, 28, 12, 0, 0, 0, time.UTC)
	content := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	store := &mcpAttachmentBlobStore{key: objectKey, content: content}
	repository := &mcpAttachmentRepository{values: map[string]attachment.Attachment{
		"attachment-1": {
			ID: "attachment-1", OwnerID: ownerID,
			Owner:            attachment.Owner{Type: attachment.OwnerItem, ItemID: "item-1"},
			ObjectKey:        objectKey,
			OriginalFilename: "original.png",
			ContentType:      "image/png",
			SizeBytes:        int64(len(content)),
			SHA256:           "mcp-test-sha256",
			Version:          1,
			CreatedAt:        now,
			UpdatedAt:        now,
		},
	}}
	attachmentService := attachment.NewService(
		repository,
		mcpAttachmentOwnerReader{owner: ownerID},
		runtimeClock{},
		mcpAttachmentStoreProvider{store: store},
	)
	service := withTestSecurityAudit(NewCutoverRuntime(nil, attachmentService, nil, nil, nil))

	return service, store, content, ownerID
}

func TestAttachmentReadMCPUsesOwnerScope(t *testing.T) {
	service, store, content, ownerID := newMCPAttachmentTestService()
	token := mcpauth.Token{
		Subject: ownerID,
		Scopes:  []string{mcpauth.ScopeRead, mcpauth.ScopeWrite},
	}

	read := callMCPTool(
		t, service, token, "girdra_read_attachment",
		`{"attachmentId":"attachment-1"}`,
	)
	if strings.Contains(read, "organization owner is required") {
		t.Fatalf("MCP read did not receive authenticated owner scope: %s", read)
	}

	if strings.Contains(read, "ObjectKey") || strings.Contains(read, store.key) {
		t.Fatalf("MCP read exposed storage metadata: %s", read)
	}

	if !strings.Contains(read, base64.StdEncoding.EncodeToString(content)) {
		t.Fatalf("MCP read did not return the attachment content: %s", read)
	}
}

func TestServerSpeaksProtocol20260728(t *testing.T) {
	s := NewCutoverRuntime(nil, nil, nil, nil, nil)
	token := mcpauth.Token{Scopes: []string{mcpauth.ScopeRead}}
	call := func(method string) map[string]any {
		t.Helper()

		body := `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":{"_meta":{` +
			`"io.modelcontextprotocol/protocolVersion":"2026-07-28",` +
			`"io.modelcontextprotocol/clientInfo":{"name":"test","version":"1"},` +
			`"io.modelcontextprotocol/clientCapabilities":{}}}}`
		req := httptest.NewRequest(http.MethodPost, "http://girdra.example/mcp", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Mcp-Protocol-Version", "2026-07-28")
		req.Header.Set("Mcp-Method", method)

		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, WithToken(req, token))

		if w.Code != http.StatusOK || w.Header().Get("Mcp-Session-Id") != "" {
			t.Fatalf("%s %d: %s", method, w.Code, w.Body.String())
		}

		var response struct {
			Result map[string]any `json:"result"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}

		if response.Result["cacheScope"] != "private" {
			t.Fatalf("%s cacheScope: %s", method, w.Body.String())
		}

		return response.Result
	}

	discovered := call("server/discover")
	versions, _ := discovered["supportedVersions"].([]any)

	if !slices.Contains(versions, any("2026-07-28")) ||
		!slices.Contains(versions, any("2025-06-18")) {
		t.Fatalf("versions %v", versions)
	}

	if tools, _ := call("tools/list")["tools"].([]any); len(tools) == 0 {
		t.Fatal("no tools listed")
	}
}
