# Phase 7: packaging, CI and the final comparison

Date: 2026-12-02.

## What was done

- **CI for the Go app** (`.github/workflows/go.yml`) on Ubuntu 24.04, Windows and macOS: format check, vet, unit tests, race detector (Linux), a test build, then the start-up test and the end-to-end test of the real app with its window hidden.
- **Packaging** (`.github/workflows/go-release.yml`): a universal macOS `.dmg`, a Windows zip and a Linux `tar.gz`. Run by hand it only produces downloads. A `go-v*` tag would also publish a **pre-release** with `SHA256SUMS`. At the time of this report nothing had been published. **Update:** the owner then approved it, and [go-v0.2.0](https://github.com/reeper316099/OutbreakScope/releases/tag/go-v0.2.0) was published as a pre-release; the three downloads match their published checksums, and v0.1.0 is still marked as the latest release.
- The TypeScript bridge is now type-checked in the existing CI.

## Results (ran)

- **All three systems passed in CI**, including the end-to-end test (ensemble, cancel, full converging fit, cancel, open CSV, save scenario, blocked network, refused link). This was the first time the Go app ran on Windows or Linux.
- The first CI run failed on all three because a placeholder file was missing from the repository; fixed.
- The packaging run succeeded on all three. I downloaded the packages. The macOS `.dmg` contains a universal (Intel and Apple silicon) app with a valid ad-hoc signature, and that app passed the start-up test on Apple silicon.

CI times for the end-to-end steps, for information only (shared virtual machines, not a benchmark): ensemble 0.5 s (Linux, Windows) and 1.5 s (macOS); fit 3.6 s (Linux), 4.3 s (Windows), 8.7 s (macOS).

## Download sizes

| System | Electron v0.1.0 | Go preview |
|---|---|---|
| macOS | 117 MB `.dmg` (Apple silicon only) | 9.3 MB `.dmg` (both chip types) |
| Windows | 115 MB installer, 105 MB portable | 4.9 MB zip (no installer) |
| Linux | 120 MB AppImage, 97 MB `.deb` | 4.1 MB `tar.gz` (no AppImage or `.deb`) |

Electron sizes are MiB as reported earlier; Go sizes are millions of bytes, so the gap is if anything slightly understated. The Windows and Linux Go packages use the system's web view, which the Electron ones bring with them.

## Final comparison

All measured on one Apple M2 Mac unless said otherwise.

| | Electron / JavaScript | Go | Difference |
|---|---|---|---|
| App on disk (Apple silicon) | 267 MB | 9.3 MB | about 29 times smaller |
| Memory when idle | 554–562 MB | 234–241 MB | about 2.3 times less |
| Start-up | 413–518 ms | 450–541 ms | no real difference |
| 1,000-run ensemble, inside the Go app: web workers against Go | 420 ms | 281 ms | 1.5 times faster |
| Full fit, inside the Go app: web workers against Go | 3.93 s | 3.54 s | 1.1 times faster |
| Standalone core against Node: scenario solve | 1.10 ms | 0.45 ms | 2.5 times (not used by the app) |
| Standalone core against Node: ensemble, one thread | 1.17–1.28 s | 0.79–0.83 s | 1.5 times |
| Standalone core against Node: fit, sequential | 25.5–26.4 s | 10.9 s | 2.4 times |
| CSV import, 100,000 rows, against Node | 126–136 ms | 32–33 ms | 4 times (not used by the app) |

**Plain summary:** the port makes the app much smaller and lighter. It does not make it start faster, and the speed-up a user can notice in the app is small.

## Not done, or not verified

- **Not all in Go.** Scenario solves, CSV and scenario file handling, exports and fit diagnostics still run as TypeScript in the app.
- Nobody has used the Go app by hand on any system. Native dialogs and menus are untested.
- The downloaded Windows and Linux packages were not run; CI ran test builds. The Intel half of the macOS app was not run.
- No installer, AppImage or `.deb`; no notarisation or code signing. Expect the same unsigned-app warnings.
- Linux needs GTK 3 and WebKitGTK 4.1; Windows needs the WebView2 runtime.
- Network blocking and navigation guarding are weaker than in Electron (see Phase 5).

## Decisions left to you

1. Whether to move the remaining TypeScript maths and file handling to Go.
2. Whether and when to retire the Electron app. Nothing has been deleted.
