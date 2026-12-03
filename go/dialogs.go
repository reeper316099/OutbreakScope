//go:build !testhooks

package main

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/reeper316099/outbreakscope/internal/shell"
)

// chooseOpenPath shows the native open dialog and returns the chosen path ("" if cancelled).
func chooseOpenPath(ctx context.Context, f shell.Filter) (string, error) {
	return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{
		Filters: []runtime.FileFilter{{DisplayName: f.Name, Pattern: f.Pattern()}},
	})
}

// chooseSavePath shows the native save dialog and returns the chosen path ("" if cancelled).
func chooseSavePath(ctx context.Context, f shell.Filter, defaultName string) (string, error) {
	return runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{
		DefaultFilename: defaultName,
		Filters:         []runtime.FileFilter{{DisplayName: f.Name, Pattern: f.Pattern()}},
	})
}

// afterReady is a hook for test builds; release builds do nothing here.
func afterReady(context.Context) {}
