#!/bin/sh
# Syntax check of Swift files on Linux (no UIKit here, so only parsing; the Mac build in CI type-checks).
# Usage: apple/tools/parse.sh <file.swift>...   (paths relative to the repo root)
cd "$(dirname "$0")/../.." || exit 1
exec docker run --rm -v "$PWD/apple:/repo/apple:ro" -w /repo swift:6.1-noble swiftc -parse "$@"
