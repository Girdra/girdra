package api

import (
	"context"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/starter"
)

// ConfigureStarter wires the installation of defaults and starter content.
func ConfigureStarter(h *Handler, service *starter.Service) { h.starter = service }

type productivityInstallInput struct {
	Body struct {
		WorkspaceID string `json:"workspaceId"`
		ListID      string `json:"listId"`
	}
}

type sampleDataBody struct {
	Items int `json:"items" doc:"Sample items that can still be removed."`
}

func (h *Handler) installProductivityDefaults(
	ctx context.Context,
	in *productivityInstallInput,
) (*configurationOutput[starter.InstallReport], error) {
	owner, err := h.starterOwner()
	if err != nil {
		return nil, problem(err)
	}

	report, err := h.starter.InstallListDefaults(ctx, owner, in.Body.WorkspaceID, in.Body.ListID)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[starter.InstallReport]{report}, nil
}

func (h *Handler) getSampleData(ctx context.Context, _ *struct{}) (*configurationOutput[sampleDataBody], error) {
	owner, err := h.starterOwner()
	if err != nil {
		return nil, problem(err)
	}

	items, err := h.starter.SampleItems(ctx, owner)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[sampleDataBody]{sampleDataBody{Items: items}}, nil
}

func (h *Handler) removeSampleData(ctx context.Context, _ *struct{}) (*configurationOutput[starter.Removal], error) {
	owner, err := h.starterOwner()
	if err != nil {
		return nil, problem(err)
	}

	removal, err := h.starter.RemoveSampleData(ctx, owner)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[starter.Removal]{removal}, nil
}

func (h *Handler) starterOwner() (string, error) {
	if h.starter == nil {
		return "", domain.ErrInvalid
	}

	return h.owner()
}
