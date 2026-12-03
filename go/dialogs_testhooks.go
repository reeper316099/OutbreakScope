//go:build testhooks

package main

import (
	"context"
	"os"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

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

// afterReady runs the test driver script named by OUTBREAKSCOPE_TEST_SCRIPT inside the page.
func afterReady(ctx context.Context) {
	if path := os.Getenv("OUTBREAKSCOPE_TEST_SCRIPT"); path != "" && ctx != nil {
		if script, err := os.ReadFile(path); err == nil {
			runtime.WindowExecJS(ctx, string(script))
			// A hidden page's timers are throttled, so Go drives the page's clock while the test script runs.
			go func() {
				for ctx.Err() == nil {
					time.Sleep(20 * time.Millisecond)
					runtime.WindowExecJS(ctx, "window.__frames&&window.__frames();window.__tick&&window.__tick()")
				}
			}()
		}
	}
}
