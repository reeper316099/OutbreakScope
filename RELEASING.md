# Releasing OutbreakScope

1. Check that the **Go app** and **UI checks** workflows are green on `main`.
2. Add an entry to `CHANGELOG.md`.
3. Optionally try the packaging without publishing: run the **Go release** workflow by hand and download its artifacts.
4. Tag and push (this publishes a pre-release):

   ```bash
   git tag -a go-v0.2.1 -m "OutbreakScope 0.2.1"
   git push origin go-v0.2.1
   ```

5. Verify a download against `SHA256SUMS` (`shasum -a 256 <file>`, or `Get-FileHash <file>` in PowerShell).
6. Work through the manual click-through in the README on a real machine. When it passes, untick "pre-release" on the release page if you want it shown as the latest.
