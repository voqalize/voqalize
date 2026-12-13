#!/usr/bin/env bash
# Run Emily's brain on this machine over Cortex. Reads the agent's secret, the
# relay URL from backend/.env, and OPENAI_API_KEY from there too or else from
# the platform's .env (both gitignored).
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
set -a
. "$here/.env"
# The demo's own key wins; the platform's is the fallback.
if [ -z "${OPENAI_API_KEY:-}" ]; then
  eval "$(grep '^OPENAI_API_KEY=' "$here/../../../../platform/.env")"
fi
set +a
cd "$here/../.."
exec uv run python -m honeywell.backend.dev_cortex
