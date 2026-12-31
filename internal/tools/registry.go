// Package tools defines the shared, allow-listed tool catalog used by transports
// and workflow execution.
package tools

import (
	"context"
	"errors"
	"sort"
	"strings"

	"girdra.dev/girdra/internal/ownerscope"
	"girdra.dev/girdra/internal/workflow"
)

type Contract struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Scope       string         `json:"scope"`
	Input       map[string]any `json:"input"`
	Output      map[string]any `json:"output"`
}

type Definition struct {
	Contract
	Execute func(context.Context, workflow.ToolRequest) (any, error)
}

type Registry struct {
	definitions map[string]Definition
}

func New(definitions ...Definition) (Registry, error) {
	registry := Registry{definitions: make(map[string]Definition, len(definitions))}
	for _, definition := range definitions {
		name := strings.TrimSpace(definition.Name)
		if name == "" || definition.Execute == nil ||
			definition.Scope != "girdra.read" && definition.Scope != "girdra.write" {
			return Registry{}, errors.New("contrat de tool invalide")
		}

		if _, exists := registry.definitions[name]; exists {
			return Registry{}, errors.New("nom de tool dupliqué")
		}

		definition.Name = name
		registry.definitions[name] = definition
	}

	return registry, nil
}

func (r Registry) Catalog() []Contract {
	result := make([]Contract, 0, len(r.definitions))
	for _, definition := range r.definitions {
		result = append(result, definition.Contract)
	}

	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })

	return result
}

func (r Registry) Contract(name string) (Contract, bool) {
	definition, ok := r.definitions[name]

	return definition.Contract, ok
}

func (r Registry) Resolve(name string) (workflow.Tool, bool) {
	definition, ok := r.definitions[name]
	if !ok {
		return nil, false
	}

	return executor(definition.Execute), true
}

func (r Registry) Invoke(ctx context.Context, name string, request workflow.ToolRequest) (any, error) {
	definition, ok := r.definitions[name]
	if !ok {
		return nil, errors.New("outil introuvable")
	}

	if request.OwnerID != "" {
		ctx = ownerscope.WithOwner(ctx, request.OwnerID)
	}

	return definition.Execute(ctx, request)
}

type executor func(context.Context, workflow.ToolRequest) (any, error)

func (e executor) Execute(ctx context.Context, request workflow.ToolRequest) (any, error) {
	if request.OwnerID != "" {
		ctx = ownerscope.WithOwner(ctx, request.OwnerID)
	}

	return e(ctx, request)
}
