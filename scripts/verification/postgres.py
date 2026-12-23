#!/usr/bin/env python3
"""Run every PostgreSQL test package on private disposable Docker databases."""

import argparse
from contextlib import contextmanager
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import time
import uuid

ROOT = Path(__file__).resolve().parents[2]
IMAGE = "postgis/postgis:18-3.6-alpine"
# Package -> database, extra environment. Every postgres-tagged package must be here.
MATRIX = {
    "./cmd/landman": ("landman_tax_integration", {}),
    "./cmd/owner-label-backfill": ("landman_owner_test_ci", {}),
    "./cmd/property-records": ("landman_records_test_ci", {}),
    "./internal/auth": ("landman_auth_test_ci", {"AUTH_TEST_DATABASE_URL": True}),
    "./internal/connector/fema": ("landman_api_test_fema", {"FEMA_API_TEST_DATABASE_URL": True}),
    "./internal/connector/union/parceljob": ("landman_parceljob_test_ci", {}),
    "./internal/connector/union/soiljob": ("soil_test_ci", {"SOIL_TEST_DATABASE_URL": True}),
    "./internal/connector/union/taxjob": ("taxworker_ci", {"TAX_SHARED_TEST_DSN": True, "TAX_SHARED_TEST_DISPOSABLE": "1"}),
    "./internal/connector/union/vacancyjob": ("landman_api_test_vacancy_ci", {"API_TEST_DATABASE_URL": True}),
    "./internal/jobs": ("landman_jobs_test_ci", {}),
    "./internal/parcelapi": ("landman_api_test_ci", {"API_TEST_DATABASE_URL": True}),
    "./internal/parcelcrm": ("landman_auth_test_ci", {"CRM_TEST_DATABASE_URL": True}),
    "./internal/parcelrecords": ("landman_records_test_ci", {"RECORDS_TEST_DATABASE_URL": True}),
    "./internal/parcelstore": ("landman_parcelstore_test_ci", {}),
    "./internal/qualification": ("landman_qualification_test_ci", {}),
    "./internal/soil": ("landman_soil_test_ci", {}),
    "./internal/taxstore": ("landman_taxstore_test_ci", {}),
    "./internal/vacancy": ("landman_api_test_vacancy_ci", {"API_TEST_DATABASE_URL": True}),
}
# These fixtures require separately supplied operator archives.
# Never silently accept any other skip.
EXPECTED_SKIPS = {
    "./cmd/landman": {"TestRealTaxInputsDisposable", "TestRealUnionTaxJobDisposable", "TestGoldenUnionTaxJobDisposable", "TestDuplicateBillingRetry", "TestParcelCommitAfterTaxActivation", "TestForeclosureRetryChecksEachCasePIN", "TestReprocessCommandDispatchesDueScreeningWithStore"},
    "./internal/connector/fema": {"TestSavedUnionArchive"},
}


def command(*args, env=None, capture=False, timeout=None):
    return subprocess.run(args, cwd=ROOT, env=env, check=True, text=True,
                          stdout=subprocess.PIPE if capture else None,
                          stderr=subprocess.PIPE if capture else None, timeout=timeout)


def tagged_packages():
    output = command("go", "list", "-tags", "postgres", "-json", "./...", capture=True).stdout
    decoder = json.JSONDecoder()
    packages = set()
    while output.strip():
        obj, end = decoder.raw_decode(output.lstrip())
        output = output.lstrip()[end:]
        files = obj.get("TestGoFiles", []) + obj.get("XTestGoFiles", [])
        directory = Path(obj["Dir"])
        if any(re.search(r"(?m)^//go:build\s+.*\bpostgres\b", (directory / file).read_text()) for file in files):
            packages.add("./" + str(directory.relative_to(ROOT)))
    return packages


def check():
    found = tagged_packages()
    missing, stale = found - MATRIX.keys(), MATRIX.keys() - found
    if missing or stale:
        raise RuntimeError(f"PostGIS package matrix mismatch: missing={sorted(missing)}, stale={sorted(stale)}")
    print(f"PostGIS matrix matches {len(found)} tagged packages", flush=True)


@contextmanager
def disposable_postgis():
    """Name only our own container, and remove only that exact container on exit."""
    name = "landman-postgres-verification-" + uuid.uuid4().hex
    command("docker", "run", "-d", "--name", name, "-e", "POSTGRES_PASSWORD=disposable",
            "-e", "POSTGRES_DB=landman_test", "-p", "127.0.0.1::5432", IMAGE, capture=True)
    try:
        binding = command("docker", "port", name, "5432/tcp", capture=True).stdout.strip()
        match = re.fullmatch(r"127\.0\.0\.1:(\d+)", binding)
        if not match or match[1] == "5432":
            raise RuntimeError(f"unsafe Docker port binding: {binding!r}")
        port = int(match[1])
        for _ in range(60):
            ready = subprocess.run(["docker", "exec", name, "pg_isready", "-h", "127.0.0.1", "-U", "postgres",
                                    "-d", "landman_test"], stdout=subprocess.DEVNULL,
                                   stderr=subprocess.DEVNULL)
            if ready.returncode == 0:
                break
            time.sleep(1)
        else:
            raise RuntimeError("private PostGIS did not become ready")
        yield port
    finally:
        command("docker", "rm", "-f", name, capture=True)


def dsn(port, database):
    return f"postgres://postgres:disposable@127.0.0.1:{port}/{database}?sslmode=disable"


def database_command(*args):
    return command(*args, env={"PATH": os.environ["PATH"]}, capture=True)


def reset_fema(port, goose):
    # Each test seeds fixed IDs and needs an empty database with this exact name.
    database_command("psql", "-X", dsn(port, "landman_test"), "-v", "ON_ERROR_STOP=1",
                     "-c", "DROP DATABASE landman_api_test_fema WITH (FORCE)")
    migrate(port, "landman_api_test_fema", goose)


def migrate(port, database, goose):
    if database != "landman_test":
        database_command("psql", "-X", dsn(port, "landman_test"), "-v", "ON_ERROR_STOP=1",
                         "-c", f"CREATE DATABASE {database}")
    database_command(goose, "-env=none", "-dir", "db/migrations", "postgres", dsn(port, database), "up")
    print(f"migrated {database}", flush=True)


def browser():
    path = os.environ.get("TEST_CHROMIUM") or shutil.which("google-chrome") or shutil.which("google-chrome-stable") or shutil.which("chromium")
    if not path or not Path(path).is_file() or not os.access(path, os.X_OK):
        raise RuntimeError("TEST_CHROMIUM or an executable packaged Chrome/Chromium is required")
    return path


def test_package(package, port, env, executable, *, run=None, skip=None):
    database, extra = MATRIX[package]
    current = dsn(port, database)
    run_env = dict(env, DATABASE_URL=current)
    for key, value in extra.items():
        run_env[key] = current if value is True else value
    if package == "./cmd/landman":
        run_env["TAX_GOLDEN_DB"] = "1"
    if package == "./cmd/property-records":
        run_env["RECORDS_TEST_DATABASE_URL"] = current
        run_env["TEST_PROPERTY_RECORDS_EXECUTABLE"] = executable
    # The FEMA tests reject default ports, remote hosts, fallback hosts, and other DB names.
    if package == "./internal/parcelapi":
        run_env["FEMA_API_TEST_DATABASE_URL"] = dsn(env["FEMA_PORT"], "landman_api_test_fema")
    if package == "./internal/connector/fema":
        run_env["FEMA_API_TEST_DATABASE_URL"] = current
    args = ["go", "test", "-race", "-tags", "postgres", package, "-count=1", "-json"]
    # Parcel API tests only read stored evidence and need both disposable DB ports.
    if package != "./internal/parcelapi":
        args = ["bash", "scripts/verification/collector-network.sh", str(port), *args]
    if run:
        args.extend(["-run", run])
    if skip:
        args.extend(["-skip", skip])
    print(f"testing {package} {run or ''}", flush=True)
    proc = subprocess.Popen(args, cwd=ROOT, env=run_env, stdout=subprocess.PIPE, text=True)
    skips = set()
    passed = False
    output = []
    test_output = {}
    failed_tests = set()
    selected_passes = set()
    for line in proc.stdout:
        try:
            event = json.loads(line)
        except json.JSONDecodeError as exc:
            proc.kill()
            raise RuntimeError(f"invalid go test JSON: {line!r}") from exc
        if event.get("Action") == "skip":
            skips.add(event.get("Test", ""))
        if event.get("Action") == "pass" and event.get("Test"):
            selected_passes.add(event["Test"])
        if event.get("Action") == "fail":
            failed_tests.add(event.get("Test", ""))
            print(f"FAIL {package}: {event.get('Test', 'package')}", file=sys.stderr)
        if event.get("Action") == "output":
            output.append(event.get("Output", ""))
            if event.get("Test"):
                test_output.setdefault(event["Test"], []).append(event.get("Output", ""))
        if event.get("Action") == "pass" and "Test" not in event:
            passed = True
    result = proc.wait()
    unexpected = skips - EXPECTED_SKIPS.get(package, set())
    required = set()
    if run:
        required = {run.removeprefix("^").removesuffix("$")}
    if package == "./cmd/property-records":
        required = {"TestWorkerClaimsPausedOperationWithoutAPI/blocked-finalization/timeout",
                    "TestWorkerClaimsPausedOperationWithoutAPI/blocked-finalization/sigterm"}
    missing = required - selected_passes
    if result or failed_tests or not passed or not selected_passes or unexpected or missing:
        for test in sorted(failed_tests):
            print("".join(test_output.get(test, []))[-5000:], file=sys.stderr)
        if result and not failed_tests:
            print("".join(output)[-5000:], file=sys.stderr)
        raise RuntimeError(f"{package}: exit={result}, passed={passed}, unexpected skips={sorted(unexpected)}, missing required passes={sorted(missing)}")
    print(f"passed {package}; allowed skips={sorted(skips)}", flush=True)


def main():
    os.environ.update(GOENV="off", GOWORK="off", GOFLAGS="")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="compare postgres-tagged packages with matrix, no Docker")
    parser.add_argument("--parcel-replay", action="store_true", help="run the fresh-baseline parcel replay fence with local fixtures only")
    args = parser.parse_args()
    check()
    if args.check:
        return
    installed = Path(command("go", "env", "GOPATH", capture=True).stdout.strip()) / "bin/goose"
    goose = str(installed) if installed.is_file() else shutil.which("goose")
    if not shutil.which("psql") or not goose:
        raise RuntimeError("installed psql and goose are required")
    if args.parcel_replay:
        env = {key: os.environ[key] for key in ("PATH", "HOME", "GOCACHE", "GOMODCACHE", "GOPATH") if key in os.environ}
        env.update(GOENV="off", GOWORK="off")
        with disposable_postgis() as port:
            migrate(port, MATRIX["./internal/connector/union/parceljob"][0], goose)
            test_package("./internal/connector/union/parceljob", port, env, "", run="^TestFreshBaselineCaptureReplayFence$")
        print("Fresh-baseline parcel replay passed", flush=True)
        return
    chromium = browser()
    env = {key: os.environ[key] for key in ("PATH", "HOME", "GOCACHE", "GOMODCACHE", "GOPATH") if key in os.environ}
    env.update(TEST_CHROMIUM=chromium, GOENV="off", GOWORK="off")
    with disposable_postgis() as port, disposable_postgis() as fema_port, tempfile.TemporaryDirectory(prefix="landman-postgres-") as temp:
        env["FEMA_PORT"] = str(fema_port)
        executable = str(Path(temp) / "property-records")
        command("go", "build", "-tags", "postgres", "-o", executable, "./cmd/property-records", env=env)
        for database in dict.fromkeys(name for name, _ in MATRIX.values() if name != "landman_api_test_fema"):
            migrate(port, database, goose)
        migrate(fema_port, "landman_test", goose)
        migrate(fema_port, "landman_api_test_fema", goose)
        fema_api_tests = ("TestStoredEvidenceGeometry", "TestFloodMapAndParcelEvidence", "TestQualificationMapActiveGenerations")
        for package in MATRIX:
            chosen_port = fema_port if package == "./internal/connector/fema" else port
            if package == "./internal/parcelapi":
                test_package(package, port, env, executable, skip="^(" + "|".join(fema_api_tests) + ")$")
                for test in fema_api_tests:
                    reset_fema(fema_port, goose)
                    test_package(package, port, env, executable, run="^" + test + "$")
            else:
                test_package(package, chosen_port, env, executable)
    print("PostGIS verification passed", flush=True)


if __name__ == "__main__":
    try:
        main()
    except (OSError, subprocess.CalledProcessError, subprocess.TimeoutExpired, RuntimeError, ValueError) as exc:
        print(f"PostGIS verification failed: {exc}", file=sys.stderr)
        if isinstance(exc, subprocess.CalledProcessError):
            print(exc.stderr or exc.stdout or "", file=sys.stderr)
        sys.exit(1)
