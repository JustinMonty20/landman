#!/usr/bin/env bash
# Only the temporary hosted runner needs permission to create user namespaces.
set -euo pipefail

probe() {
  local routes
  routes=$(unshare --map-current-user --net --keep-caps sh -ec 'ip link set lo up; ip route show default') || return 1
  [[ -z "$routes" ]]
}

if probe; then
  exit 0
fi
[[ ${GITHUB_ACTIONS:-} == true && ${RUNNER_ENVIRONMENT:-} == github-hosted ]] || exit 1

# Limit the AppArmor permission to the distribution's unshare executable.
binary=$(realpath "$(command -v unshare)")
[[ $(stat -c %u "$binary") == 0 && ! -w "$binary" ]]
printf 'profile landman-test-network %s flags=(unconfined) {\n  userns,\n}\n' "$binary" |
  sudo -n apparmor_parser -r
probe
