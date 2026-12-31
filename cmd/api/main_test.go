package main

import (
	"testing"

	"girdra.dev/girdra/internal/platform/app"
	"go.uber.org/fx"
)

func TestFxGraph(t *testing.T) {
	if err := fx.ValidateApp(app.Module); err != nil {
		t.Fatal(err)
	}
}
