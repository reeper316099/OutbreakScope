# OutbreakScope, Go version (preview)

A [Wails](https://wails.io) desktop app: the numerical core, file rules and security checks are Go; the interface is the shared TypeScript UI in `../src` shown in the system web view. Teaching models, not forecasts. Reports comparing it with the Electron version: [docs/go-port](../docs/go-port/README.md).

## Build

Needs Go and the Wails CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`). No Node. Linux also needs `libgtk-3-dev` and `libwebkit2gtk-4.1-dev`, and `-tags webkit2_41`.

```bash
go run ./cmd/buildfrontend && wails build
```

If macOS code signing fails with "resource fork ... not allowed" (folders synced by iCloud), run `xattr -cr build/bin/OutbreakScope.app && codesign --force --deep --sign - build/bin/OutbreakScope.app`.

## Test

```bash
go test . ./internal/...
```

The tests in `e2e/` drive a built app with its window hidden. Build with `wails build -tags testhooks`, then set `OUTBREAKSCOPE_BIN` and `OUTBREAKSCOPE_E2E_BIN` to the executable and run `go test -v ./e2e`. Never ship a `testhooks` build.

## What the app needs on the user's machine

macOS: nothing extra. Windows: the Microsoft Edge WebView2 runtime (preinstalled on Windows 11 and most Windows 10). Linux: GTK 3 and WebKitGTK 4.1.
