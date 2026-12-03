# Phase 5: the Go desktop shell

Date: 2026-12-02. Machine: Apple M2, 8 cores, 16 GB, macOS 27.

## What was done

There is now a **working OutbreakScope desktop app built with Go and Wails**, with no Electron and no Node at run time. It opens the same user interface in the operating system's web view.

- `go/main.go`, `app.go`, `menu.go`: the window, the four bound methods that replace the Electron preload (`openFile`, `saveFile`, `openExternal`, `getAppInfo`), the native menu, single-instance lock and window position memory.
- `go/internal/shell`: the security and file rules as plain Go, tested without a window: the link allowlist, safe file names, file type, size (5 MB to open, 50 MB to save) and binary checks, save-request validation, window-state validation and the Content-Security-Policy.
- `go/cmd/prepfrontend`: turns the built web UI into the folder the Go app embeds and adds a small bridge script that provides `window.outbreakscope` and the menu events, so **the UI code itself is unchanged**.
- Test builds (`-tags testhooks`) can replace the native file dialogs with fixed paths. Release builds do not contain that code.

**In this phase the maths still runs in the web view** (the same TypeScript and web workers). The Go core from phases 1 to 4 is not yet connected to the UI; that is Phase 6. So nothing in this phase makes calculations faster inside the app.

## Tests (ran and passed)

- Go tests for the shell rules: allowlist (including look-alike hosts, credentials, other ports and `javascript:`/`file:` links), file names, opening files (wrong type, binary, too large, missing, directory, invalid UTF-8), save validation, window state, security headers. Coverage 90.8%.
- **Smoke test of the real app** (`go/e2e`): launches the built app with its window hidden, waits until it has drawn the first result, and checks its self-tests: the page has no `require` or `process`, the exposed API is exactly the four functions, and a web worker runs under the strict Content-Security-Policy. All passed.
- All earlier Go tests still pass.

## Size, start-up and memory: the full app, like for like

Both apps now show the same interface, so this is the first fair comparison. Apple silicon, window hidden, start-up measured from launch until the first result is on screen, memory three seconds later, median of 5 launches.

- **Size on disk (unpacked app): Electron 267 MB, Go 9.2 MB. The Go app is about 29 times smaller.**
- **Download size:** the released Electron `.dmg` is 117 MB; the Go app zips to 3.9 MB (about 30 times smaller). No Go `.dmg` has been built yet, so this is zip against dmg.
- **Memory (all the app's processes): Electron 554 to 562 MB, Go 234 to 241 MB. About 2.3 times less.**
- **Start-up: no real difference.** Electron's medians were 413 and 518 ms in two rounds, Go's were 450 to 541 ms. (Phase 0 measured about 1.0 s for Electron on a busier machine.) The Go app is **not** faster to start. The first launch after a build is slower for both (up to 3.5 s for Electron, 1.1 s for Go).
- Memory is summed per process, so shared pages are counted more than once, in both apps by the same method. For Go it includes the system's WebKit helper processes that appeared when the app started.
- The UI bundle inside the Go app is 0.85 MB.

## Security: what is the same and what is weaker

Same as before: a strict Content-Security-Policy (no inline code, `connect-src 'none'`), exactly four functions exposed to the page, all file requests validated in the native process, and an https-only link allowlist.

**Weaker than the Electron version, and worth knowing:**

- Electron cancelled every network request at the browser-session level. A system web view offers no such hook, so the Go app relies on the Content-Security-Policy alone to block network loads.
- Electron blocked navigation away from the app natively. Here a script in the page intercepts link clicks and `window.open`; there is no native guard behind it.
- Electron checked which page sent each request. Wails has no equivalent; only the app's own page is ever loaded.

## Other differences and limits

- **Building still needs Node** to bundle the web UI. Only the finished app is free of it. Removing that is part of Phase 6.
- The menu has no zoom or reload items (Wails does not provide them).
- Restoring the window position cannot see screen offsets on multi-monitor setups, so it is more conservative.
- The console shows one blocked `eval`: a bundled library probes whether it is allowed and falls back when it is not.
- File dialogs, the menu and link opening are **not** covered by an automated end-to-end test yet, and I have not clicked through the window by hand.
- **Only macOS (Apple silicon) was built and run. Windows and Linux are untested.**
- The macOS build is ad-hoc signed by hand (the build tool's own signing fails inside the synced Desktop folder).

## Build it

```bash
npm ci && npm run build
```

```bash
cd go && go run ./cmd/prepfrontend ../out/renderer && wails build
```

## Next

Phase 6: connect the Go core to the UI (scenario runs, ensembles, fits and file handling), remove the Node build step, and add end-to-end tests of the interface.
