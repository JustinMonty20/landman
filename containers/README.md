# Fargate container images

## Scope

Build two `linux/amd64` images. The ingestion image contains `landman` and PDF tools. All county ingestion commands use that image. The property-record image contains the independent Go worker and Chromium. Neither image contains the API, UI, database, source captures, or credentials.

This work does not create AWS resources, publish images, change running services, or configure task launches. Do not deploy the API change until independent property-record task execution and recovery are available.

## Build

Run these commands from the repository root with Docker BuildKit:

```sh
docker buildx build --platform linux/amd64 --target ingestion --load \
  -t landman-ingestion:fargate-local -f containers/Dockerfile .
docker buildx build --platform linux/amd64 --target property-records --load \
  -t landman-property-records:fargate-local -f containers/Dockerfile .
```

The Dockerfile pins the build frontend, Go 1.27.5 builder, and Alpine 3.24 runtime by digest. Build arguments cannot replace these base images. The build rejects malformed APK pins and any difference between the installed package inventory and the target lock file. Go modules use `go.sum` verification. Compilation uses no network, excludes local paths and version-control metadata, and disables CGo. Build caches are not copied into the runtime images.

The allowlist in `.dockerignore` excludes operator settings, Git history, artifacts, infrastructure state, and UI assets from the build context. The runtime contains only installed packages, their version lock, and the required Go executable. Both images use UID and GID 10001. Root owns `/work` and the worker executables. Workers cannot modify these paths even if the root filesystem is writable. Keep the root filesystem read-only at runtime and mount writable temporary storage at `/tmp`. Set-user-ID and set-group-ID file permissions are removed.

Do not use the mutable local image tags for deployment. After approval, publish a verified image and use its digest in task definitions. Image publication is outside this work.

## Commands and scheduling

The image entrypoint is the executable. Supply only its arguments:

```sh
docker run --rm landman-ingestion:fargate-local run union.parcels
docker run --rm landman-property-records:fargate-local --help
```

The ingestion example shows the argument format, not a verified live import command. Supply settings, persistent evidence storage, and approved inputs before any live run. Check current source counts against application limits before starting an import.

Use independent EventBridge schedules to start `landman run <job-id>` tasks. Each task runs its existing job and exits. The image also preserves `schedule`, replay, repair, and aggregate command behavior. Do not run `schedule` for jobs also started by EventBridge. It keeps the task running between jobs and continues to consume compute.

The property-record command scans due settings once, claims at most one operation by default, and exits. Use `--max-operations=N` for a bounded batch of 1 to 100 operations. `--timeout` defaults to ten minutes and includes startup and source work. After a timeout or SIGTERM, cleanup has at most five additional seconds. If cleanup cannot finish, the command logs `stage=cleanup-timeout` and exits with status 1. Unfinished leases remain available for recovery after expiry. Worker database statements have a five-second limit and lock waits have a two-second limit, including detached finalization writes. These limits do not change county ingestion. Existing per-source deadlines, database claims, source locks, publication checks, and denial pauses remain in the service. An empty queue is a successful run. Partial source outcomes remain in PostgreSQL; a successful process exit does not establish successful collection for every source.

Set `PROPERTY_RECORDS_ENABLED=true` on the API only when a separate worker is available. Configure an on-demand task launch after the API saves a manual request. Configure independent scheduled checks and recovery for failed launches and expired leases. These launch controls are not implemented here. A task launch is not evidence that the requested collection succeeded.

## Accepted browser security trade-off

The default keeps Chromium sandbox protection enabled. Fargate execution requires the explicit worker setting:

```text
PROPERTY_RECORDS_DISABLE_SANDBOX=true
```

The operator approved this exception to the original sandbox-enabled requirement. It disables Chromium's internal sandbox; it does not make that protection unnecessary. An exploited page could access worker memory, its database credentials, writable temporary files, and permitted network destinations without escaping the Fargate task. Fargate isolation protects a different boundary. Do not describe these protections as equivalent.

The setting affects only the independent worker. It is validated as a boolean and is logged without secret values. Browser options do not disable Chromium's web-security or site-isolation settings. The worker does not ignore certificate errors, enable single-process mode, or disable same-origin protection. A fresh private browser profile is removed after each read. Do not reuse source cookies or bypass a denied request or challenge.

The parcel number is validated and the production navigation URL is fixed. Subsidiary requests remain site-controlled and subject to the existing request budget. That budget is not a network destination allowlist. Database network access remains necessary for this combined worker. Do not claim that the browser cannot reach the database network.

## Fargate deployment requirements

- Use a separate task for each execution. Do not place the browser with the API, database, or other privileged processes.
- Use UID/GID 10001, a read-only root filesystem, dropped Linux capabilities, and container init-process support. Do not use privileged mode or add `SYS_ADMIN`.
- Mount disposable writable storage at `/tmp`. The image declares this volume with the base directory's temporary-file permissions. Verify ownership and access on Fargate. Do not mount private host directories or database volumes there.
- Mount persistent private evidence storage for ingestion. Several existing command paths still select a local artifact store. Fargate temporary storage is not retained evidence. This image does not select the existing S3 backend or implement input upload manifests. Tax and FEMA commands still need the documented operator file paths and persistent artifact directories.
- Inject only required secrets through the selected AWS secret configuration. Do not include secrets in images, build arguments, command arguments, or logs. Distinguish the ECS execution role used for image pulls, logs, and secret injection from the task role available to application code. The current property-record worker does not need application AWS permissions.
- Permit no public inbound access. Permit database access only to the approved database security group on port 5432. Restrict outbound access as far as source requirements permit. HTTPS access alone does not restrict destination domains or prevent requests to private addresses. Security groups do not provide domain-name allowlists.
- Set explicit CPU, memory, ephemeral-storage, and stop-time limits. Allow at least ten seconds for the container stop procedure so the five-second application cleanup allowance can complete. The local verifier uses two CPUs and 1 GiB for bounded browser fixtures. This is not production sizing for county ingestion or representative source pages. Go uses its runtime CPU-limit handling; do not set a fixed `GOMAXPROCS` without measurements.
- Preserve independent source calendars. Alert on task launch failures, nonzero process exits, and unsuccessful stored operation outcomes. Keep source publication and notification delivery separate.

Do not enable production schedules until manual tasks, retained evidence, migrations, private networking, and failure recovery have been verified. No Fargate deployment has been measured by these local checks.

## Local verification

Run the verifier with existing local image tags, or add `--build`:

```sh
bash scripts/verification/fargate-images.sh --build
# Optional repeated synthetic tax jobs for resource samples:
bash scripts/verification/fargate-images.sh --measure
# Optional worker race checks on a Linux amd64 host with a C compiler:
bash scripts/verification/fargate-images.sh --race-worker
# Download scanner data and scan local images without publishing them:
bash scripts/verification/fargate-images-scan.sh
```

It requires Go and Docker. It compiles the repository's pinned Goose version for the disposable migration container. It creates and removes its own disposable PostGIS container and internal Docker network. No database port is published to the host. It does not read `.env`, use the operator database, or contact county sources.

The verifier checks package tools, non-root execution, read-only files, missing configuration, local PDF fixtures, the synthetic CI tax job, browser request and denial fixtures, failed browser startup, profile cleanup, PostgreSQL coordination, independent worker claims, empty-queue completion, and SIGTERM during database startup and blocked finalization. The finalization checks run the actual worker executable through a local database proxy. They verify the worker SQL limits, block a finalization write, stop database replies, check timeout and SIGTERM exit bounds, and reclaim the expired lease. The tax job uses a separate disposable database and the existing local CI guard. `--measure` repeats that small golden tax test 25 times; the default runs it once. `--race-worker` compiles the race-test executable on the host, then runs it with the actual worker executable in a pinned Debian verification container on the same internet-blocked test network. No database host port is opened. Browser fixtures use the approved sandbox-disabled mode. No result establishes browser-sandbox protection.

Evidence is saved under `artifacts/verify/fargate-images/`. Container statistics are samples, not guaranteed peak measurements. The container timestamps measure local execution after creation, not image download or Fargate placement. Fixture tests do not measure full-county import performance or source compatibility from AWS IP addresses.

The separate scan script pins Trivy 0.77.0 by digest. It scans both final images for vulnerabilities and secrets, scans repository files for secrets, and creates a software bill of materials, which is a package inventory, for each image. It fails on detected secrets or high/critical vulnerabilities. It saves lower-severity findings without hiding them. Keep the scanner version, database date, image ID, complete findings, and scan exit status with the evidence. A clean scan does not prove that an image has no vulnerabilities.

See [verification results](VERIFICATION.md) for the saved local results and limits.

## Package maintenance

Refresh base-image and frontend digests deliberately. Resolve operating-system updates, regenerate complete APK locks, and rebuild both images. Update affected Go modules and rerun source tests. Never suppress a finding only to make a scan pass.

Version pins prevent silent package changes. Alpine repositories can remove old package revisions; a missing pinned revision must fail the build. These locks are not a permanent package archive. Preserve approved image digests and package inventories. Byte-identical complete image output is not claimed because package installation can create timestamps; verify executable hashes separately when checking repeat builds.
