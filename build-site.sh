#!/usr/bin/env bash
#
# Builds the WebAssembly module, assembles the static site in site/ and writes
# its service worker.

set -euo pipefail
cd "$(dirname "$0")"

readonly SRC_DIR="web"
readonly OUT_DIR="site"

# First 8 hex digits of the file's SHA-256, used as the cache-busting name part.
hash8() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | cut -c1-8
    else
        shasum -a 256 "$1" | cut -c1-8
    fi
}

rm -rf "$OUT_DIR"
mkdir -p "$OUT_DIR/assets"

echo "→ Building converter.wasm"
GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w -buildid=" -o "$OUT_DIR/assets/converter.wasm" .

echo "→ Copying wasm_exec.js from Go toolchain"
install -m 0644 "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$OUT_DIR/assets/wasm_exec.js"

wasm_hash=$(hash8 "$OUT_DIR/assets/converter.wasm")
js_hash=$(hash8 "$OUT_DIR/assets/wasm_exec.js")
mv "$OUT_DIR/assets/converter.wasm" "$OUT_DIR/assets/converter.${wasm_hash}.wasm"
mv "$OUT_DIR/assets/wasm_exec.js" "$OUT_DIR/assets/wasm_exec.${js_hash}.js"

echo "→ Assembling $OUT_DIR/"
install -m 0644 "$SRC_DIR/favicon.ico" "$SRC_DIR/icon.svg" "$SRC_DIR/icon.png" \
    "$SRC_DIR/manifest.webmanifest" "$SRC_DIR/og-image.png" "$SRC_DIR/_headers" \
    "$SRC_DIR/404.html" "$OUT_DIR/"
sed -e "s|assets/converter\.wasm|assets/converter.${wasm_hash}.wasm|g" \
    -e "s|assets/wasm_exec\.js|assets/wasm_exec.${js_hash}.js|g" \
    "$SRC_DIR/index.html" >"$OUT_DIR/index.html"

echo "→ Writing service worker"
PRECACHE=(
    "index.html"
    "favicon.ico"
    "icon.svg"
    "icon.png"
    "manifest.webmanifest"
    "assets/converter.${wasm_hash}.wasm"
    "assets/wasm_exec.${js_hash}.js"
)

# Changes whenever a precached file changes, which is what retires the old cache.
version=$(
    for file in "${PRECACHE[@]}"; do
        hash8 "$OUT_DIR/$file"
    done >"$OUT_DIR/.hashes"
    hash8 "$OUT_DIR/.hashes"
    rm -f "$OUT_DIR/.hashes"
)

# Cloudflare Pages answers /index.html with a 308 to /, so cache the served URL.
urls=()
for file in "${PRECACHE[@]}"; do
    if [[ $file == "index.html" ]]; then
        urls+=("/")
    else
        urls+=("/$file")
    fi
done

assets_json=$(printf '"%s", ' "${urls[@]}")
sed -e "s|__VERSION__|${version}|" \
    -e "s|__ASSETS__|[${assets_json%, }]|" \
    "$SRC_DIR/sw.js" >"$OUT_DIR/sw.js"

size=$(du -h "$OUT_DIR/assets/converter.${wasm_hash}.wasm" | cut -f1)
echo "✓ Done (converter.${wasm_hash}.wasm: ${size})"
echo "  Serve the $OUT_DIR/ directory with any static file server, e.g.:"
echo "  python3 -m http.server -d $OUT_DIR 8080"
