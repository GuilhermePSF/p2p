#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

ADDR="${1:-127.0.0.1:8000}"

if command -v nix-shell >/dev/null 2>&1; then
    echo "Documentation server on http://${ADDR} ..."
    exec nix-shell \
        -p python3Packages.mkdocs python3Packages.mkdocs-material python3Packages.pymdown-extensions \
        --run "mkdocs serve -a ${ADDR}"
fi

if [ ! -d ".venv" ]; then
    echo "Creating virtualenv and installing MkDocs..."
    python3 -m venv .venv
    # shellcheck source=/dev/null
    source .venv/bin/activate
    pip install mkdocs mkdocs-material
else
    # shellcheck source=/dev/null
    source .venv/bin/activate
fi

echo "Documentation server on http://${ADDR} ..."
exec mkdocs serve -a "${ADDR}"
