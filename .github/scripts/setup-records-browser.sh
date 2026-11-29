#!/usr/bin/env bash
set -euo pipefail

: "${RUNNER_TEMP:?RUNNER_TEMP must point to the runner's temporary directory}"
: "${GITHUB_ENV:?GITHUB_ENV must point to the runner's environment file}"
[[ -d "$RUNNER_TEMP" && -f "$GITHUB_ENV" ]] || { echo 'Runner temporary directory or environment file missing' >&2; exit 1; }

browser=''
for name in google-chrome google-chrome-stable; do
  if candidate="$(command -v "$name")" && [[ -x "$candidate" ]]; then
    browser="$candidate"
    break
  fi
done
[[ -n "$browser" ]] || { echo 'No executable packaged Google Chrome on PATH' >&2; exit 1; }
"$browser" --version

profile="$(mktemp -d "$RUNNER_TEMP/records-chrome.XXXXXXXX")"
trap 'rm -rf -- "$profile"' EXIT
# The packaged Chrome launcher retains its distro sandbox. Never pass --no-sandbox.
if ! timeout --signal=TERM --kill-after=2s 20s "$browser" \
    --headless --no-first-run --no-default-browser-check \
    --user-data-dir="$profile" --dump-dom about:blank > "$profile/dom.html"; then
  echo 'Packaged Chrome could not start with its default sandbox' >&2
  exit 1
fi
if ! grep -qi '<html' "$profile/dom.html"; then
  echo 'Packaged Chrome did not render about:blank' >&2
  exit 1
fi
printf 'TEST_CHROMIUM=%s\n' "$browser" >> "$GITHUB_ENV"
