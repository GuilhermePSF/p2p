#!/usr/bin/env bash
set -e
cd "$(dirname "$0")"

if [ ! -d ".venv" ]; then
    echo "Creating virtualenv and installing MkDocs..."
    python3 -m venv .venv
    source .venv/bin/activate
    pip install mkdocs mkdocs-material
else
    source .venv/bin/activate
fi

echo "🚀 Starting PlayP2P Documentation server on http://127.0.0.1:8000 ..."
mkdocs serve -a 127.0.0.1:8000
