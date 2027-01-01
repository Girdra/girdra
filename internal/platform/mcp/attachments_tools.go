package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"go.girdra.dev/girdra/internal/attachment"
	"go.girdra.dev/girdra/internal/document"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/mcpauth"
)

type attachmentOwnerIn struct {
	OwnerType string `json:"ownerType"`
	ItemID    string `json:"itemId,omitempty"`
}
type attachmentUploadIn struct {
	attachmentOwnerIn
	ParentVersion uint64 `json:"parentVersion"`
	Filename      string `json:"filename"`
	ContentType   string `json:"contentType"`
	DataBase64    string `json:"dataBase64"`
}
type attachmentVersionIn struct {
	AttachmentID string `json:"attachmentId"`
	Version      uint64 `json:"version"`
}
type attachmentRenameIn struct {
	AttachmentID string `json:"attachmentId"`
	Version      uint64 `json:"version"`
	Filename     string `json:"filename"`
}
type attachmentReadIn struct {
	AttachmentID string `json:"attachmentId"`
}

func attachmentOwner(in attachmentOwnerIn) attachment.Owner {
	return attachment.Owner{
		Type:   in.OwnerType,
		ItemID: in.ItemID,
	}
}

type attachmentMetadataOut struct {
	ID               string
	OwnerID          string
	Owner            attachment.Owner
	OriginalFilename string
	ContentType      string
	SizeBytes        int64
	SHA256           string
	Version          uint64
	domain.Archive
	CreatedAt time.Time
	UpdatedAt time.Time
}

func attachmentMetadata(value attachment.Attachment) attachmentMetadataOut {
	return attachmentMetadataOut{
		ID: value.ID, OwnerID: value.OwnerID, Owner: value.Owner,
		OriginalFilename: value.OriginalFilename, ContentType: value.ContentType,
		SizeBytes: value.SizeBytes, SHA256: value.SHA256, Version: value.Version,
		Archive: value.Archive, CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt,
	}
}

func attachmentMetadataList(values []attachment.Attachment) []attachmentMetadataOut {
	if values == nil {
		return nil
	}

	out := make([]attachmentMetadataOut, len(values))
	for index, value := range values {
		out[index] = attachmentMetadata(value)
	}

	return out
}

func decodeMCPAttachment(data string) ([]byte, error) {
	if len(data) > base64.StdEncoding.EncodedLen(maxMCPAttachmentSize) {
		return nil, fmt.Errorf(
			"attachment too large for MCP: 10 MiB at most",
		)
	}

	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, fmt.Errorf("invalid dataBase64: %w", err)
	}

	if len(decoded) > maxMCPAttachmentSize {
		return nil, fmt.Errorf(
			"attachment too large for MCP: 10 MiB at most",
		)
	}

	return decoded, nil
}

func (s *Services) readAttachment(
	ctx context.Context,
	_ *sdk.CallToolRequest,
	in attachmentReadIn,
) (*sdk.CallToolResult, out, error) {
	if s.attachments == nil {
		return nil, out{}, fmt.Errorf("attachments are not available")
	}

	value, body, err := s.attachments.Open(ctx, in.AttachmentID)
	if err != nil {
		return nil, out{}, err
	}

	defer func() { _ = body.Close() }()

	data, err := io.ReadAll(io.LimitReader(body, maxMCPAttachmentSize+1))
	if err != nil {
		return nil, out{}, fmt.Errorf("read the attachment: %w", err)
	}

	if len(data) > maxMCPAttachmentSize {
		return nil, out{}, fmt.Errorf(
			"attachment too large for MCP: 10 MiB at most",
		)
	}

	var content sdk.Content
	if strings.HasPrefix(value.ContentType, "image/") {
		content = &sdk.ImageContent{MIMEType: value.ContentType, Data: data}
	} else {
		content = &sdk.EmbeddedResource{
			Resource: &sdk.ResourceContents{
				URI:      "girdra://attachments/" + value.ID,
				MIMEType: value.ContentType,
				Blob:     data,
			},
		}
	}

	return &sdk.CallToolResult{Content: []sdk.Content{content}}, out{}, nil
}

// attachmentTools registers the attachment tools.
func (s *Services) attachmentTools() {
	add(
		s,
		"girdra_list_attachments",
		"List the metadata of the attachments of an item.",
		mcpauth.ScopeRead,
		true,
		false,
		func(ctx context.Context, in attachmentOwnerIn) (any, error) {
			if s.attachments == nil {
				return nil, fmt.Errorf("attachments are not available")
			}

			values, err := s.attachments.List(ctx, attachmentOwner(in))
			if err != nil {
				return nil, err
			}

			return attachmentMetadataList(values), nil
		},
	)
	addWithToolResult(
		s,
		"girdra_read_attachment",
		"Read an active attachment for AI analysis. Returns the private image or binary document, 10 MiB at most.",
		mcpauth.ScopeRead,
		true,
		false,
		s.readAttachment,
	)
	add(
		s,
		"girdra_upload_attachment",
		"Upload a base64-encoded attachment to an item. Images and PDF are accepted; 10 MiB at most over MCP.",
		mcpauth.ScopeWrite,
		false,
		false,
		func(ctx context.Context, in attachmentUploadIn) (any, error) {
			if s.attachments == nil {
				return nil, fmt.Errorf("attachments are not available")
			}

			data, err := decodeMCPAttachment(in.DataBase64)
			if err != nil {
				return nil, err
			}

			value, err := s.attachments.Upload(
				ctx,
				attachmentOwner(in.attachmentOwnerIn),
				in.ParentVersion,
				document.Blob{
					Content:     bytes.NewReader(data),
					Filename:    in.Filename,
					ContentType: in.ContentType,
				},
			)
			if err != nil {
				return nil, err
			}

			return attachmentMetadata(value), nil
		},
	)
	add(
		s,
		"girdra_archive_attachment",
		"Archive an attachment. Its content is kept.",
		mcpauth.ScopeWrite,
		false,
		true,
		func(ctx context.Context, in attachmentVersionIn) (any, error) {
			if s.attachments == nil {
				return nil, fmt.Errorf("attachments are not available")
			}

			value, err := s.attachments.Archive(ctx, in.AttachmentID, in.Version)
			if err != nil {
				return nil, err
			}

			return attachmentMetadata(value), nil
		},
	)
	add(
		s,
		"girdra_restore_attachment",
		"Restore an archived attachment.",
		mcpauth.ScopeWrite,
		false,
		false,
		func(ctx context.Context, in attachmentVersionIn) (any, error) {
			if s.attachments == nil {
				return nil, fmt.Errorf("attachments are not available")
			}

			value, err := s.attachments.Restore(ctx, in.AttachmentID, in.Version)
			if err != nil {
				return nil, err
			}

			return attachmentMetadata(value), nil
		},
	)
	add(
		s,
		"girdra_rename_attachment",
		"Rename an attachment without changing its content.",
		mcpauth.ScopeWrite,
		false,
		false,
		func(ctx context.Context, in attachmentRenameIn) (any, error) {
			if s.attachments == nil {
				return nil, fmt.Errorf("attachments are not available")
			}

			value, err := s.attachments.Rename(
				ctx,
				in.AttachmentID,
				in.Version,
				in.Filename,
			)
			if err != nil {
				return nil, err
			}

			return attachmentMetadata(value), nil
		},
	)
}
