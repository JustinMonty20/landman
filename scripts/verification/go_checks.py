"""Check Go source files and run fixture tests without application settings."""

import json
import os
from pathlib import Path
import subprocess
import sys

# Browser tests run in the PostGIS job. Private files and external services
# are opt-in checks, never prerequisites for the source job.
OPTIONAL = {
    "internal/parcelrecords": {
        "TestBrowserRecordPage", "TestBrowserSubsidiaryDenialBlocksLaterRequests",
        "TestBrowserFailureAndProfileCleanup", "TestSpatialBrowserLocalJS",
    },
    "internal/connector/fema": {"TestSavedUnionArchive"},
    "internal/connector/union": {
        "TestBillingMeasuredFile", "TestDelinquentMeasuredFile",
        "TestForeclosureLocalFile", "TestPipelineOperatorPDF",
    },
    "internal/taxartifact": {"TestS3Contract"},
}


def check_format():
    files = subprocess.check_output([
        "git", "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", "*.go",
    ]).split(b"\0")
    paths = [Path(os.fsdecode(f)) for f in files if f and os.path.lexists(f)]
    if not paths or any(p.is_symlink() or not p.is_file() for p in paths):
        sys.exit("Expected regular Go files. Check the working tree.")
    changed = subprocess.check_output(["gofmt", "-l", "--", *paths], text=True)
    if changed:
        sys.exit("Run gofmt -w on these files:\n" + changed)


def check_results(events):
    skipped = []
    passed = False
    failed = False
    logs = {}
    for line in events:
        event = json.loads(line)
        action = event["Action"]
        test = event.get("Test")
        package = event.get("Package", "").removeprefix("github.com/JustinMonty20/landman/")
        if action == "pass" and test:
            passed = True
        if action == "skip" and test and test not in OPTIONAL.get(package, ()):
            skipped.append(f"{package}: {test}")
        if action == "output":
            logs.setdefault((package, test), []).append(event["Output"])
        if action == "build-output":
            print(event["Output"], end="")
        if action in ("pass", "fail", "skip"):
            lines = logs.pop((package, test), [])
            if action == "fail":
                failed = True
                print("".join(lines), end="")
            if not test:
                print(action, package, flush=True)
    if failed:
        sys.exit("Go tests failed.")
    if skipped:
        sys.exit("Unexpected skip. Supply the missing fixture or document the opt-in input:\n"
                 + "\n".join(skipped))
    if not passed:
        sys.exit("No Go tests passed. Check package discovery.")


def isolated_go(fuzz=False):
    env = {key: os.environ[key] for key in ("PATH", "HOME", "GOCACHE", "GOMODCACHE", "GOPATH")
           if key in os.environ}
    env.update(GOENV="off", GOWORK="off")
    subprocess.run(["go", "mod", "download"], env=env, check=True)
    # Drop capabilities after enabling loopback. Root would invalidate permission tests.
    command = ["unshare", "--map-current-user", "--net", "--keep-caps", "sh", "-ec",
               'ip link set lo up; exec setpriv --bounding-set=-all --inh-caps=-all '
               '--ambient-caps=-all "$@"', "isolated", "go", "test"]
    if fuzz:
        listing = subprocess.check_output(command + ["-list=^Fuzz", "-json", "./..."], env=env)
        targets = []
        for line in listing.splitlines():
            event = json.loads(line)
            name = event.get("Output", "").strip()
            if name.startswith("Fuzz") and name.isidentifier():
                targets.append((event["Package"], name))
        if not targets:
            sys.exit("No fuzz targets found.")
        for package, name in targets:
            print(package, name, flush=True)
            subprocess.run(command + ["-run=^$", "-fuzz=^" + name + "$", "-fuzztime=10s",
                                      "-parallel=2", package], env=env, check=True)
        return
    command.extend(["-race", "-json", "-count=1", "./..."])
    with subprocess.Popen(command, env=env, stdout=subprocess.PIPE) as process:
        check_results(process.stdout)
        if process.wait():
            sys.exit(process.returncode)


if __name__ == "__main__":
    match sys.argv[1:]:
        case ["format"]:
            check_format()
        case ["test"]:
            isolated_go()
        case ["fuzz"]:
            isolated_go(fuzz=True)
        case _:
            sys.exit("Use format, test, or fuzz.")
