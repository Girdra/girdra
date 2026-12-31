package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"girdra.dev/girdra/internal/attachment"
	"girdra.dev/girdra/internal/document"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/platform/httpproblem"
	"girdra.dev/girdra/internal/productivity"
	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
)

const (
	maxAttachmentFileSize    = 25 << 20
	maxAttachmentRequestSize = 26 << 20
	maxAttachmentCountItems  = 200
)

type attachmentBody struct {
	ID               string     `json:"id"`
	OwnerType        string     `json:"ownerType"`
	ItemID           string     `json:"itemId,omitempty"`
	OriginalFilename string     `json:"originalFilename"`
	ContentType      string     `json:"contentType"`
	SizeBytes        int64      `json:"sizeBytes"`
	SHA256           string     `json:"sha256"`
	Version          uint64     `json:"version"`
	ArchivedAt       *time.Time `json:"archivedAt,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

type (
	attachmentOutput       struct{ Body attachmentBody }
	attachmentsOutput      struct{ Body []attachmentBody }
	attachmentCountsOutput struct{ Body map[string]int }
)

type attachmentOwnerInput struct {
	OwnerType string `query:"ownerType"`
	ItemID    string `query:"itemId"`
}
type attachmentVersionInput struct {
	ID   string `path:"id"`
	Body struct {
		Version uint64 `json:"version" minimum:"1"`
	}
}
type attachmentRenameInput struct {
	ID   string `path:"id"`
	Body struct {
		Filename string `json:"filename" minLength:"1" maxLength:"255"`
		Version  uint64 `json:"version" minimum:"1"`
	}
}
type attachmentCountsInput struct {
	ListID  string `query:"listId"`
	ItemIDs string `query:"itemIds"`
}

func attachmentView(value attachment.Attachment) attachmentBody {
	return attachmentBody{
		ID: value.ID, OwnerType: value.Owner.Type, ItemID: value.Owner.ItemID,
		OriginalFilename: value.OriginalFilename,
		ContentType:      value.ContentType, SizeBytes: value.SizeBytes, SHA256: value.SHA256,
		Version: value.Version, ArchivedAt: value.ArchivedAt, CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt,
	}
}

func attachmentOwner(in *attachmentOwnerInput) attachment.Owner {
	return attachment.Owner{
		Type:   in.OwnerType,
		ItemID: in.ItemID,
	}
}

func (h *Handler) registerAttachments(api huma.API) {
	reg(
		api,
		http.MethodGet,
		"/api/v1/attachments",
		"list-attachments",
		h.listAttachments,
	)
	reg(
		api,
		http.MethodGet,
		"/api/v1/attachments/counts",
		"count-item-attachments",
		h.countItemAttachments,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/attachments/{id}/archive",
		"archive-attachment",
		h.archiveAttachment,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/attachments/{id}/restore",
		"restore-attachment",
		h.restoreAttachment,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/attachments/{id}/rename",
		"rename-attachment",
		h.renameAttachment,
	)
}

func (h *Handler) countItemAttachments(
	ctx context.Context,
	in *attachmentCountsInput,
) (*attachmentCountsOutput, error) {
	if h.attachments == nil || h.organization == nil {
		return nil, huma.NewError(
			http.StatusServiceUnavailable,
			"Gestion des documents indisponible.",
		)
	}

	if strings.TrimSpace(in.ListID) == "" || strings.TrimSpace(in.ItemIDs) == "" ||
		len(in.ItemIDs) > 16*1024 {
		return nil, problem(domain.ErrInvalid)
	}

	requestedIDs := strings.Split(in.ItemIDs, ",")
	if len(requestedIDs) > maxAttachmentCountItems {
		return nil, problem(domain.ErrInvalid)
	}

	ownerID, err := domain.OwnerFromContext(ctx)
	if err != nil {
		return nil, problem(err)
	}

	items, err := h.organization.ListItems(
		ctx,
		ownerID,
		in.ListID,
		productivity.OrganizationFilter{},
	)
	if err != nil {
		return nil, problem(err)
	}

	itemsInList := make(map[string]struct{}, len(items))
	for _, item := range items {
		itemsInList[item.ID] = struct{}{}
	}

	itemIDs := make([]string, 0, len(requestedIDs))

	seen := make(map[string]struct{}, len(requestedIDs))
	for _, id := range requestedIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			return nil, problem(domain.ErrInvalid)
		}

		if _, exists := seen[id]; exists {
			continue
		}

		if _, exists := itemsInList[id]; !exists {
			return nil, problem(domain.ErrNotFound)
		}

		seen[id] = struct{}{}
		itemIDs = append(itemIDs, id)
	}

	counts, err := h.attachments.CountActiveByItems(ctx, itemIDs)
	if err != nil {
		return nil, problem(err)
	}

	for _, id := range itemIDs {
		if _, exists := counts[id]; !exists {
			counts[id] = 0
		}
	}

	return &attachmentCountsOutput{Body: counts}, nil
}

func (h *Handler) listAttachments(
	ctx context.Context,
	in *attachmentOwnerInput,
) (*attachmentsOutput, error) {
	if h.attachments == nil {
		return nil, huma.NewError(
			http.StatusServiceUnavailable,
			"Gestion des documents indisponible.",
		)
	}

	values, err := h.attachments.List(ctx, attachmentOwner(in))
	if err != nil {
		return nil, problem(err)
	}

	out := make([]attachmentBody, len(values))
	for i, value := range values {
		out[i] = attachmentView(value)
	}

	return &attachmentsOutput{Body: out}, nil
}

func (h *Handler) archiveAttachment(
	ctx context.Context,
	in *attachmentVersionInput,
) (*attachmentOutput, error) {
	if h.attachments == nil {
		return nil, huma.NewError(
			http.StatusServiceUnavailable,
			"Gestion des documents indisponible.",
		)
	}

	value, err := h.attachments.Archive(ctx, in.ID, in.Body.Version)
	if err != nil {
		return nil, problem(err)
	}

	return &attachmentOutput{Body: attachmentView(value)}, nil
}

func (h *Handler) restoreAttachment(
	ctx context.Context,
	in *attachmentVersionInput,
) (*attachmentOutput, error) {
	if h.attachments == nil {
		return nil, huma.NewError(
			http.StatusServiceUnavailable,
			"Gestion des documents indisponible.",
		)
	}

	value, err := h.attachments.Restore(ctx, in.ID, in.Body.Version)
	if err != nil {
		return nil, problem(err)
	}

	return &attachmentOutput{Body: attachmentView(value)}, nil
}

func (h *Handler) renameAttachment(
	ctx context.Context,
	in *attachmentRenameInput,
) (*attachmentOutput, error) {
	if h.attachments == nil {
		return nil, huma.NewError(
			http.StatusServiceUnavailable,
			"Gestion des documents indisponible.",
		)
	}

	value, err := h.attachments.Rename(
		ctx,
		in.ID,
		in.Body.Version,
		in.Body.Filename,
	)
	if err != nil {
		return nil, problem(err)
	}

	return &attachmentOutput{Body: attachmentView(value)}, nil
}

func (h *Handler) registerAttachmentUploads(router *gin.Engine) {
	router.POST("/api/v1/attachments", h.uploadAttachment)
	router.GET("/api/v1/attachments/:id/preview", h.previewAttachment)
}

func (h *Handler) uploadAttachment(c *gin.Context) {
	if h.attachments == nil {
		attachmentError(
			c,
			huma.NewError(
				http.StatusServiceUnavailable,
				"Gestion des documents indisponible.",
			),
		)

		return
	}

	c.Request.Body = http.MaxBytesReader(
		c.Writer,
		c.Request.Body,
		maxAttachmentRequestSize,
	)

	file, err := c.FormFile("file")
	if err != nil {
		attachmentError(
			c,
			errors.Join(
				domain.ErrInvalid,
				errors.New(
					"un fichier est requis et ne doit pas dépasser 25 Mio",
				),
			),
		)

		return
	}

	if err := validateAttachmentFileSize(file.Size); err != nil {
		attachmentError(c, err)

		return
	}

	content, err := file.Open()
	if err != nil {
		attachmentError(c, err)

		return
	}

	defer func() { _ = content.Close() }()

	version, err := parseAttachmentVersion(c.PostForm("parentVersion"))
	if err != nil {
		attachmentError(c, err)

		return
	}

	owner := attachment.Owner{
		Type:   c.PostForm("ownerType"),
		ItemID: c.PostForm("itemId"),
	}

	contentType := file.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	value, err := h.attachments.Upload(
		c.Request.Context(),
		owner,
		version,
		document.Blob{
			Content:     content,
			Filename:    file.Filename,
			ContentType: contentType,
		},
	)
	if err != nil {
		attachmentError(c, err)

		return
	}

	c.JSON(http.StatusCreated, attachmentView(value))
}

func (h *Handler) previewAttachment(c *gin.Context) {
	if h.attachments == nil {
		attachmentError(
			c,
			huma.NewError(
				http.StatusServiceUnavailable,
				"Gestion des documents indisponible.",
			),
		)

		return
	}

	value, content, err := h.attachments.Open(
		c.Request.Context(),
		c.Param("id"),
	)
	if err != nil {
		attachmentError(c, err)

		return
	}

	defer func() { _ = content.Close() }()

	header := make([]byte, 512)

	headerSize, readErr := io.ReadFull(content, header)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		attachmentError(c, readErr)

		return
	}

	contentType, disposition := attachmentPreviewType(header[:headerSize])
	c.DataFromReader(
		http.StatusOK,
		value.SizeBytes,
		contentType,
		io.MultiReader(bytes.NewReader(header[:headerSize]), content),
		map[string]string{
			"Cache-Control":          cacheControlNoStore,
			"X-Content-Type-Options": "nosniff",
			"Content-Disposition": mime.FormatMediaType(
				disposition,
				map[string]string{"filename": value.OriginalFilename},
			),
		},
	)
}

func attachmentPreviewType(header []byte) (contentType, disposition string) {
	contentType = attachment.DetectContentType(header)
	if contentType == "" {
		return "application/octet-stream", "attachment"
	}

	return contentType, "inline"
}

func validateAttachmentFileSize(size int64) error {
	if size > maxAttachmentFileSize {
		return errors.Join(
			domain.ErrInvalid,
			errors.New("un fichier est requis et ne doit pas dépasser 25 Mio"),
		)
	}

	return nil
}

func parseAttachmentVersion(value string) (uint64, error) {
	var version uint64
	if _, err := fmt.Sscan(value, &version); err != nil || version == 0 {
		return 0, errors.Join(
			domain.ErrInvalid,
			errors.New("parentVersion doit être un entier positif"),
		)
	}

	return version, nil
}

func attachmentError(c *gin.Context, err error) {
	if err != nil {
		_ = c.Error(err)
	}

	status := http.StatusInternalServerError
	detail := detailInternalError

	switch {
	case errors.Is(err, domain.ErrNotFound):
		status, detail = http.StatusNotFound, "Ressource introuvable."
	case errors.Is(err, domain.ErrConflict),
		errors.Is(err, domain.ErrArchived),
		errors.Is(err, domain.ErrNotArchived):
		status, detail = http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrInvalid):
		status, detail = http.StatusUnprocessableEntity, err.Error()
	}

	if status == http.StatusInternalServerError {
		detail = "Le stockage des documents a rencontré une erreur. Consultez les logs de l’API pour le détail technique."
	}

	httpproblem.Abort(c, status, http.StatusText(status), detail)
}
