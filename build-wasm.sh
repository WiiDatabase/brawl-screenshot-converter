#!/usr/bin/env bash
#
# Builds the WebAssembly module and assembles the static site in web/.

set -euo pipefail
cd "$(dirname "$0")"

echo "→ Building converter.wasm"
GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w -buildid=" -o web/converter.wasm .

echo "→ Copying wasm_exec.js from Go toolchain"
install -m 0644 "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/wasm_exec.js

size=$(du -h web/converter.wasm | cut -f1)
echo "✓ Done (converter.wasm: ${size})"
echo "  Serve the web/ directory with any static file server, e.g.:"
echo "  python3 -m http.server -d web 8080"
