#!/usr/bin/env bash
# Test local images with synthetic inputs and a new disposable database.
set -Eeuo pipefail
cd "$(dirname "$0")/../.."
root=$PWD
evidence="$root/artifacts/verify/fargate-images"
mkdir -p "$evidence/bin" "$evidence/fixtures/records"
docker=${DOCKER:-docker}
ingestion=landman-ingestion:fargate-local
records=landman-property-records:fargate-local
suffix="$$"
network="landman-fargate-verify-$suffix"
database="landman-fargate-db-$suffix"
check="landman-fargate-check-$suffix"
cleanup() {
  "$docker" rm -f -v "$check" "$database" >/dev/null 2>&1 || true
  "$docker" network rm "$network" >/dev/null 2>&1 || true
}
trap cleanup EXIT

build=false
race_worker=false
repeats=1
for option in "$@"; do
  case "$option" in
    --build) build=true ;;
    --measure) repeats=25 ;;
    --race-worker) race_worker=true ;;
    *) echo 'Usage: fargate-images.sh [--build] [--measure] [--race-worker]' >&2; exit 2 ;;
  esac
done
if [[ $build == true ]]; then
  "$docker" buildx build --platform linux/amd64 --target ingestion --load -t "$ingestion" -f containers/Dockerfile .
  "$docker" buildx build --platform linux/amd64 --target property-records --load -t "$records" -f containers/Dockerfile .
fi

"$docker" image inspect "$ingestion" "$records" > "$evidence/images.json"
# Check image permissions without a read-only mount masking writable paths.
for image in "$ingestion" "$records"; do
  "$docker" run -i --rm --network none --cap-drop ALL --security-opt no-new-privileges \
    --entrypoint /bin/sh "$image" -es <<'CHECK'
      test "$(id -u):$(id -g)" = 10001:10001
      test "$PWD" = /work
      test ! -w /work
      test -w /tmp
      test ! -w /usr/local/bin
      for binary in /usr/local/bin/*; do
        test "$(stat -c "%u:%g:%a" "$binary")" = 0:0:555
      done
      privileged=$(find /bin /sbin /usr /lib -type f -perm /6000)
      test -z "$privileged"
CHECK
done
common=(--rm --init --read-only --cap-drop ALL --security-opt no-new-privileges --cpus 2 --memory 1g --pids-limit 512 --tmpfs '/tmp:rw,nosuid,nodev,size=512m,mode=1777')
"$docker" run "${common[@]}" --network none --entrypoint /bin/sh "$ingestion" -ec 'test -s /etc/ssl/certs/ca-certificates.crt; test -f /usr/share/zoneinfo/America/New_York; pdftotext -v'
"$docker" run "${common[@]}" --network none --entrypoint /bin/sh "$records" -ec 'chromium --version'
"$docker" run "${common[@]}" --network none "$records" --help
if "$docker" run "${common[@]}" --network none "$records" > "$evidence/missing-config.log" 2>&1; then
  echo 'Worker accepted missing settings' >&2; exit 1
fi
grep -q 'DATABASE_URL is required' "$evidence/missing-config.log"

# Do not inherit application or test database settings from the operator shell.
unset DATABASE_URL RECORDS_TEST_DATABASE_URL TEST_CHROMIUM
CGO_ENABLED=0 go test -c -tags postgres -o "$evidence/bin/records.test" ./internal/parcelrecords
CGO_ENABLED=0 go test -c -tags postgres -o "$evidence/bin/worker.test" ./cmd/property-records
if [[ $race_worker == true ]]; then
  CGO_ENABLED=1 go test -c -race -tags postgres -o "$evidence/bin/worker-race.test" ./cmd/property-records
fi
CGO_ENABLED=0 GOBIN="$evidence/bin" go install github.com/pressly/goose/v3/cmd/goose@v3.30.0
CGO_ENABLED=0 go test -c -o "$evidence/bin/union.test" ./internal/connector/union
CGO_ENABLED=0 go test -c -tags postgres -o "$evidence/bin/landman.test" ./cmd/landman
cp -R internal/parcelrecords/testdata "$evidence/fixtures/records/"
mkdir -p "$evidence/fixtures/union"
cp -R internal/connector/union/testdata "$evidence/fixtures/union/"
mkdir -p "$evidence/fixtures/internal/connector/union" "$evidence/fixtures/cmd/landman"
cp -R internal/connector/union/testdata "$evidence/fixtures/internal/connector/union/"
printf '#!/bin/sh\nexec /usr/bin/chromium --no-sandbox "$@"\n' > "$evidence/fixtures/browser"
printf '%s\n' '#!/bin/sh' "printf '%s\\n' \"\$@\" > \"\$TEST_BROWSER_ARGUMENTS_PATH\"" 'exit 1' > "$evidence/fixtures/argument-browser"
chmod 755 "$evidence/fixtures/browser" "$evidence/fixtures/argument-browser"
"$docker" run "${common[@]}" --network none -v "$evidence/bin:/checks:ro" -v "$evidence/fixtures:/fixtures:ro" -w /fixtures/union --entrypoint /checks/union.test "$ingestion" -test.v -test.run 'Test(Foreclosure|Pipeline)' -test.timeout 2m

"$docker" network create --internal "$network" >/dev/null
"$docker" run -d --name "$database" --network "$network" -e POSTGRES_PASSWORD=disposable -e POSTGRES_DB=landman_records_test_fargate postgis/postgis:18-3.6-alpine >/dev/null
ready=false
for _ in {1..60}; do
  if "$docker" exec "$database" pg_isready -h 127.0.0.1 -U postgres -d landman_records_test_fargate >/dev/null 2>&1; then ready=true; break; fi
  sleep 1
done
if [[ $ready != true ]]; then echo 'Disposable database did not start' >&2; exit 1; fi
container_dsn="postgres://postgres:disposable@$database:5432/landman_records_test_fargate?sslmode=disable"
"$docker" run "${common[@]}" --network "$network" -e GOOSE_DRIVER=postgres -e GOOSE_DBSTRING="$container_dsn" -v "$evidence/bin:/checks:ro" -v "$root/db/migrations:/migrations:ro" --entrypoint /checks/goose "$ingestion" -dir /migrations up

: > "$evidence/browser-stats.jsonl"
"$docker" run -d --init --name "$check" --read-only --cap-drop ALL --security-opt no-new-privileges --cpus 2 --memory 1g --pids-limit 512 --tmpfs /tmp:rw,nosuid,nodev,size=512m,mode=1777 --network "$network" -e RECORDS_TEST_DATABASE_URL="$container_dsn" -e TEST_CHROMIUM=/fixtures/browser -e TEST_BROWSER_ARGUMENTS_EXECUTABLE=/fixtures/argument-browser -v "$evidence/bin:/checks:ro" -v "$evidence/fixtures:/fixtures:ro" -w /fixtures/records --entrypoint /checks/records.test "$records" -test.v -test.timeout 5m >/dev/null
while [[ $("$docker" inspect -f '{{.State.Running}}' "$check") == true ]]; do
  "$docker" stats --no-stream --format '{{json .}}' "$check" >> "$evidence/browser-stats.jsonl"
done
"$docker" logs "$check" > "$evidence/browser-tests.log" 2>&1
result=$("$docker" inspect -f '{{.State.ExitCode}}' "$check")
"$docker" inspect "$check" > "$evidence/browser-container.json"
if [[ $result != 0 ]]; then echo "Browser fixture tests failed: $result" >&2; exit "$result"; fi
"$docker" rm -v "$check" >/dev/null
"$docker" run "${common[@]}" --network "$network" -e RECORDS_TEST_DATABASE_URL="$container_dsn" -e TEST_PROPERTY_RECORDS_EXECUTABLE=/usr/local/bin/property-records -v "$evidence/bin:/checks:ro" --entrypoint /checks/worker.test "$records" -test.v -test.timeout 1m 2>&1 | tee "$evidence/worker-tests.log"
if [[ $race_worker == true ]]; then
  "$docker" create --name "$check" "$records" >/dev/null
  "$docker" cp "$check:/usr/local/bin/property-records" "$evidence/bin/property-records"
  "$docker" rm -v "$check" >/dev/null
  "$docker" run "${common[@]}" --user 10001:10001 --network "$network" -e RECORDS_TEST_DATABASE_URL="$container_dsn" -e TEST_PROPERTY_RECORDS_EXECUTABLE=/checks/property-records -v "$evidence/bin:/checks:ro" --entrypoint /checks/worker-race.test debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 -test.v -test.timeout 1m 2>&1 | tee "$evidence/deadline-race.log"
fi
started=$(date +%s%N)
"$docker" run "${common[@]}" --network "$network" -e DATABASE_URL="$container_dsn" -e PROPERTY_RECORDS_DISABLE_SANDBOX=true "$records" --timeout=20s
finished=$(date +%s%N)
printf '{"local_empty_worker_container_wall_ns":%s}\n' "$((finished-started))" > "$evidence/startup.json"

# Run the CI golden tax lane against a separate database in this disposable container.
"$docker" exec "$database" createdb -U postgres landman_test
"$docker" run "${common[@]}" --network "container:$database" -e GOOSE_DRIVER=postgres -e GOOSE_DBSTRING='postgres://postgres:disposable@127.0.0.1:5432/landman_test?sslmode=disable' -v "$evidence/bin:/checks:ro" -v "$root/db/migrations:/migrations:ro" --entrypoint /checks/goose "$ingestion" -dir /migrations up
: > "$evidence/ingestion-stats.jsonl"
"$docker" run -d --init --name "$check" --read-only --cap-drop ALL --security-opt no-new-privileges --cpus 2 --memory 1g --tmpfs /tmp:rw,nosuid,nodev,size=512m,mode=1777 --network "container:$database" -e DATABASE_URL='postgres://postgres:disposable@127.0.0.1:5432/landman_test?sslmode=disable' -e TAX_GOLDEN_DB=1 -e GITHUB_ACTIONS=true -v "$evidence/bin:/checks:ro" -v "$evidence/fixtures:/fixtures:ro" -w /fixtures/cmd/landman --entrypoint /checks/landman.test "$ingestion" -test.v -test.run '^TestGoldenUnionTaxCI$' -test.count="$repeats" -test.timeout 2m >/dev/null
while [[ $("$docker" inspect -f '{{.State.Running}}' "$check") == true ]]; do
  "$docker" stats --no-stream --format '{{json .}}' "$check" >> "$evidence/ingestion-stats.jsonl"
done
"$docker" logs "$check" > "$evidence/ingestion-tests.log" 2>&1
result=$("$docker" inspect -f '{{.State.ExitCode}}' "$check")
"$docker" inspect "$check" > "$evidence/ingestion-container.json"
if [[ $result != 0 ]]; then echo "Ingestion fixture job failed: $result" >&2; exit "$result"; fi
"$docker" rm -v "$check" >/dev/null

# Verify signal handling while startup waits for a database reply.
"$docker" pause "$database" >/dev/null
"$docker" run -d --init --name "$check" --read-only --cap-drop ALL --security-opt no-new-privileges --tmpfs /tmp:rw,nosuid,nodev,size=64m,mode=1777 --network "$network" -e DATABASE_URL="$container_dsn" "$records" >/dev/null
sleep 1
"$docker" kill --signal TERM "$check" >/dev/null
result=$("$docker" wait "$check")
"$docker" logs "$check" > "$evidence/shutdown.log" 2>&1
"$docker" inspect "$check" > "$evidence/shutdown-container.json"
"$docker" unpause "$database" >/dev/null
if [[ $result != 0 ]]; then echo "Worker shutdown failed: $result" >&2; exit 1; fi
echo 'Image checks passed. Browser fixtures used the approved sandbox-disabled mode. No county source was contacted.'
