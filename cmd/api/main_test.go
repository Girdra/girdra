package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/platform/app"
	"go.uber.org/fx"
)

func TestFxGraph(t *testing.T) {
	if err := fx.ValidateApp(app.Module); err != nil {
		t.Fatal(err)
	}
}

func TestFindCommand(t *testing.T) {
	for arguments, found := range map[string]bool{
		"recovery-link":  true,
		"public-address": true,
		"public-address https://girdra.example.com": true,
		"serve":                           false,
		"recovery-link other@example.com": false,
		"public-address https://girdra.example.com --force": false,
	} {
		if got := findCommand(strings.Fields(arguments)); (got != nil) != found {
			t.Errorf("%q found = %t, want %t", arguments, got != nil, found)
		}
	}
}

func TestRunCommand(t *testing.T) {
	for name, test := range map[string]struct {
		run          command
		code         int
		stdout, errs string
	}{
		"success": {func(_ context.Context, out io.Writer) error {
			_, err := io.WriteString(out, "link")

			return err
		}, 0, "link", ""},
		"failure": {func(context.Context, io.Writer) error { return errors.New("no database") }, 1, "", "no database"},
		"unknown": {nil, 2, "", "Usage"},
	} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := runCommand(test.run, &stdout, &stderr)
			if code != test.code || stdout.String() != test.stdout || !strings.Contains(stderr.String(), test.errs) {
				t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
			}
		})
	}
}
