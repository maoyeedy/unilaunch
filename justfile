# unilaunch -- Go Bubble Tea v2 launcher for Unity projects.
# Recipes run under bash (Git bash on Windows, system bash on Linux/macOS).
# Build output goes to bin/ (gitignored); install copies to ~/.local/bin.

set shell := ["bash", "-cu"]
set quiet

# List recipes.
default:
    @just --list

# --- build -----------------------------------------------------------------

# Build the binary into bin/ (file name follows go env GOEXE).
[group('build')]
build:
    @mkdir -p bin
    @CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "bin/unilaunch$(go env GOEXE)" ./cmd/unilaunch
    @echo "ok: bin/unilaunch$(go env GOEXE)"

# Build and copy to ~/.local/bin.
[group('build')]
install: build
    @mkdir -p ~/.local/bin
    @cp "bin/unilaunch$(go env GOEXE)" ~/.local/bin/
    @[[ ":$PATH:" == *":$HOME/.local/bin:"* ]] || echo "WARNING: ~/.local/bin is not on PATH" >&2
    @echo "ok: installed to ~/.local/bin/unilaunch$(go env GOEXE)"

# Build release archives + checksums.txt into dist/: just release-build <tag> (e.g. v0.1.0).
[group('build')]
release-build version:
    scripts/release.sh "{{version}}" dist

# Remove build output.
[group('build')]
clean:
    @rm -rf bin/ dist/
    @echo "ok: clean"

# --- check -----------------------------------------------------------------

# Vet + build + test: the full check.
[group('check')]
check: build
    go vet ./...
    go test ./...
    @echo "ok: vet + tests pass"

# Run all tests.
[group('check')]
test:
    go test ./...

# Format all Go files with gofmt.
[group('check')]
fmt:
    gofmt -w .

# Run benchmarks with allocation stats.
[group('check')]
bench:
    go test -bench=. -benchmem -run=NONE ./internal/...

# Run tests with the race detector (needs cgo).
[group('check')]
race:
    CGO_ENABLED=1 go test -race ./...

# --- run -------------------------------------------------------------------

# Build and run the TUI.
[group('run')]
run: build
    @"./bin/unilaunch$(go env GOEXE)"

# Drive the built binary on a pty and assert rendered states.
[group('run')]
probe: build
    bun scripts/probe.ts

# Compare with the installed Unity Hub: fields | words <regex> | window [file]
[group('run')]
[positional-arguments]
hub *args:
    bun scripts/hub.ts "$@"

# Regenerate the README screenshots in docs/assets
[group('run')]
readme-shots: build
    scripts/readme-shots.sh

# Screenshots of made-up projects via VHS; --live for your own (requires vhs, ffmpeg, bun)
[group('run')]
[positional-arguments]
capture *args: build
    bun scripts/capture/run.ts "$@"
