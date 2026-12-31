package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"girdra.dev/girdra/internal/platform/app"
	"go.uber.org/fx"
)

func TestFxGraph(t *testing.T) {
	if err := fx.ValidateApp(app.Module); err != nil {
		t.Fatal(err)
	}
}

func TestMaintenanceCommands(t *testing.T) {
	printLink := func(_ context.Context, out io.Writer) error {
		_, err := io.WriteString(out, "link")

		return err
	}
	fail := func(context.Context, io.Writer) error { return errors.New("no database") }

	for name, test := range map[string]struct {
		arguments    []string
		command      func(context.Context, io.Writer) error
		code         int
		stdout, errs string
	}{
		"recovery":        {[]string{"recovery-link"}, printLink, 0, "link", ""},
		"failure":         {[]string{"recovery-link"}, fail, 1, "", "no database"},
		"unknown":         {[]string{"serve"}, printLink, 2, "", "Usage"},
		"extra arguments": {[]string{"recovery-link", "other@example.com"}, printLink, 2, "", "Usage"},
	} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := runCommand(test.arguments, &stdout, &stderr, test.command)
			if code != test.code || stdout.String() != test.stdout || !strings.Contains(stderr.String(), test.errs) {
				t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
			}
		})
	}
}
