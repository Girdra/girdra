package main

import (
	"time"

	"girdra.dev/girdra/internal/platform/app"
	"go.uber.org/fx"
)

// startTimeout leaves room for a data migration on a large database.
const startTimeout = 15 * time.Minute

func main() { fx.New(app.Module, fx.StartTimeout(startTimeout)).Run() }
