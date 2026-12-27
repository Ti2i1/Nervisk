# Contributing to Nervisk

Create a focused branch and describe the user-visible change, the checks you ran and any remaining limitations. See [Project status](STATUS.md) for current priorities.

## Development

- Format Go files with `gofmt`. Keep the native Wails bridge, loopback HTTP adapter and TypeScript types in sync with shared Go models.
- Keep network collection separate from UI refresh. Preserve missing samples, counter resets and the boundary between live measurements and simulation.
- Include migration, restart and compatibility coverage when changing SQLite storage.
- Use synthetic packets, loopback and authorized networks for tests. Keep credentials, live captures, database files and build output out of source control.

## Verification

Build the [frontend and service](README.md#build-from-source) before running the checks from the repository root.

```sh
npm --prefix frontend run check
npm --prefix frontend run build
go test ./...
go vet ./...
go build -trimpath -o bin/ ./cmd/...
go test -race ./...
python tests/compare.py docs/foundation/before.jsonl docs/foundation/after.jsonl --check docs/foundation/RESULTS.md
```

The race detector needs a supported CGO toolchain. Install Playwright in a Python virtual environment for browser tests.

```sh
python -m pip install playwright
python -m playwright install chromium
python tests/lifecycle.py
python tests/ui.py
python tests/receivers.py
python tests/device_api.py
```

Set `CHROMIUM_PATH` to an existing Chromium-based browser to use it instead. The tests use isolated data directories and loopback targets. Review changes and verify the corresponding builds before distributing packages.

### Desktop and screenshots

On Windows with WebView2, run the embedded desktop against an isolated service after building the frontend and `bin/steadynetd.exe`.

```powershell
go test -count=1 -tags desktop,production,e2e -run '^TestDesktopService$' -timeout 80s .
```

Run `python tests/screenshots.py --out bin/preview` to review the five console screenshots. Omit `--out` to refresh the files in `docs/`. The capture runs in a temporary profile with the built-in demo. Verify the demo label, graphs and complete tables before publishing. Run `python tests/docs.py` to check the local links.
