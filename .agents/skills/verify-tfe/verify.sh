#!/usr/bin/env bash
set -euo pipefail

base=infra/terraform
mirror=${TF_MIRROR:-$base/.terraform/providers}
if [[ ! -d $mirror ]]; then
  echo 'Set TF_MIRROR to a trusted local provider mirror.' >&2
  exit 2
fi
mirror=$(realpath "$mirror")
tmp=$(mktemp -d)
trap 'status=$?; rm -rf -- "$tmp"; exit "$status"' EXIT
mkdir "$tmp/home"

tf() {
  env -i PATH="$PATH" HOME="$tmp/home" CHECKPOINT_DISABLE=1 \
    AWS_EC2_METADATA_DISABLED=true TF_INPUT=0 terraform "$@"
}

tf version
tf -chdir="$base" fmt -check -recursive -no-color
roots=("$base")
if [[ -d $base/bootstrap ]]; then
  roots+=("$base/bootstrap")
fi
for root in "${roots[@]}"; do
  echo "Checking $root"
  work="$tmp/$root"
  mkdir -p "$work/tests"
  cp "$root"/*.tf "$root/.terraform.lock.hcl" "$work/"
  shopt -s nullglob
  suites=("$root"/*.tftest.hcl "$root"/tests/*.tftest.hcl)
  for suite in "${suites[@]}"; do
    if ! grep -Eq '^[[:space:]]*mock_provider[[:space:]]+"aws"' "$suite" ||
       grep -Eq '^[[:space:]]*provider[[:space:]]+"' "$suite"; then
      echo "Expected only mock providers: $suite" >&2
      exit 2
    fi
    cp "$suite" "$work/${suite#"$root/"}"
  done
  shopt -u nullglob
  tf -chdir="$work" init -backend=false -lockfile=readonly -plugin-dir="$mirror" -no-color
  tf -chdir="$work" validate -no-color
  if ((${#suites[@]})); then
    tf -chdir="$work" test -no-color
  elif grep -Eq '^[[:space:]]*resource[[:space:]]' "$work"/*.tf; then
    echo "Missing mock tests for $root" >&2
    exit 2
  else
    echo 'No test suites. Validation only.'
  fi
done
