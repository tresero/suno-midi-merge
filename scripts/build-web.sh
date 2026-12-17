#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 Jon Griffin
# Build the static web page into dist/: the HTML/CSS/JS from web/, the merge
# engine compiled to WebAssembly, and Go's matching wasm_exec.js loader.
set -eu
cd "$(dirname "$0")/.."
rm -rf dist
mkdir -p dist
cp -R web/. dist/
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o dist/merge.wasm ./cmd/wasm
root=$(go env GOROOT)
if [ -f "$root/lib/wasm/wasm_exec.js" ]; then
	cp "$root/lib/wasm/wasm_exec.js" dist/
else
	cp "$root/misc/wasm/wasm_exec.js" dist/
fi
# Go's BSD license covers wasm_exec.js and the Go runtime inside merge.wasm.
# Homebrew keeps it one level above GOROOT.
if [ -f "$root/LICENSE" ]; then
	cp "$root/LICENSE" dist/LICENSE-go.txt
else
	cp "$root/../LICENSE" dist/LICENSE-go.txt
fi
echo "Built dist/ ($(du -sh dist | cut -f1))"
