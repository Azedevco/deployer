#!/usr/bin/env bash
# Syntax and lint checks of the deployer itself (the deployer project's check() runs this).
set -euo pipefail
cd "$(dirname "$0")"
for f in bin/deploy bootstrap.sh check.sh examples/projects/*.sh; do bash -n "$f"; done
python3 -m py_compile webhook/server.py
if command -v shellcheck >/dev/null; then shellcheck -S warning bin/deploy bootstrap.sh check.sh; fi
echo "checks passed"
