#!/usr/bin/env bash
# Expose only the disposable PostgreSQL port inside a loopback-only network.
set -euo pipefail
if [[ ${1-} == --isolated ]]; then
  port=$2
  socket=$3
  shift 3
  socat "TCP4-LISTEN:$port,bind=127.0.0.1,reuseaddr,fork" "UNIX-CONNECT:$socket" &
  proxy=$!
  trap 'kill "$proxy"' EXIT
  for _ in {1..100}; do
    if pg_isready -q -h 127.0.0.1 -p "$port" -U postgres -d landman_test; then
      "$@"
      exit 0
    fi
    kill -0 "$proxy"
    sleep 0.05
  done
  echo "Cannot reach the disposable database from the isolated network" >&2
  exit 1
fi

port=${1:?expected database port}
shift
[[ $port =~ ^[0-9]+$ && $port -gt 1024 && $port -le 65535 && $port -ne 5432 ]] || exit 2
dir=$(mktemp -d)
cleanup() {
  local status=$? relay_status=0
  if ! kill "$relay" 2>/dev/null; then
    echo "Database relay exited before cleanup" >&2
    if ((status == 0)); then status=1; fi
  fi
  wait "$relay" || relay_status=$?
  if ((relay_status != 0 && relay_status != 143 && status == 0)); then
    status=$relay_status
  fi
  rm -rf -- "$dir"
  exit "$status"
}
socat "UNIX-LISTEN:$dir/db,fork" "TCP4:127.0.0.1:$port" &
relay=$!
trap cleanup EXIT
for _ in {1..100}; do
  if [[ -S $dir/db ]]; then break; fi
  kill -0 "$relay"
  sleep 0.02
done
[[ -S $dir/db ]]
unshare --map-current-user --net --keep-caps sh -ec '
  ip link set lo up
  exec setpriv --bounding-set=-all --inh-caps=-all --ambient-caps=-all "$@"
' isolated bash "$0" --isolated "$port" "$dir/db" "$@"
