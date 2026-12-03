//go:build testhooks

package main

import (
	"context"
	"os"

	"github.com/reeper316099/outbreakscope/internal/shell"
)

// Test builds (go build -tags testhooks) replace the native dialogs with fixed paths from the environment so automated tests
// can use the real open and save code without a person. Release builds never contain this file.

// chooseOpenPath returns OUTBREAKSCOPE_TEST_OPEN ("" means the dialog was cancelled).
func chooseOpenPath(_ context.Context, _ shell.Filter) (string, error) {
	return os.Getenv("OUTBREAKSCOPE_TEST_OPEN"), nil
}

// chooseSavePath returns OUTBREAKSCOPE_TEST_SAVE ("" means the dialog was cancelled).
func chooseSavePath(_ context.Context, _ shell.Filter, _ string) (string, error) {
	return os.Getenv("OUTBREAKSCOPE_TEST_SAVE"), nil
}
