#!/usr/bin/env bash
set -euo pipefail
# Local synthetic captures and a new disposable PostGIS database only.
cd "$(git rev-parse --show-toplevel)"
exec python3 scripts/verification/postgres.py --parcel-replay
