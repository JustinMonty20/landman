# Local image verification

## Scope and environment

Verification date: 2026-12-06 UTC. Target: `linux/amd64`. Tests used local Docker Engine 29.9.2 and Go 1.27.4. Runtime fixture containers had two CPUs, 1 GiB memory, a non-root user, a read-only root filesystem, dropped capabilities, and temporary writable storage.

No AWS resources were created. No images were published. No live county source or operator database was used. Fargate placement, image download, network access, and production sizing remain unverified.

## Verified images

These are local Docker image IDs, not registry deployment digests.

| Image | Local image ID | Local image size | OS packages |
| --- | --- | --- | --- |
| Ingestion | `sha256:34019bdc19fd0904ff97a5ae0a36a13417d8c28b8d43ea508c1efcf5984223ec` | 82.8 MB | 49 |
| Property records | `sha256:3a85eff31d8dabd10c6b103c31ff4d5b8b3a5a78925bf00e0dfcc8466eac3988` | 1.32 GB | 251 |

The runtime uses Alpine 3.24.4 packages. Chromium is `158.0.8127.107-r0`. The Dockerfile records base-image and frontend digests. APK lock files record exact OS package versions. The browser image includes the packaged Chromium dependencies; it does not include Go build tools, Node.js, Playwright, or ChromeDriver. Do not remove browser libraries without compatibility tests.

## Security checks

Trivy 0.77.0 scanned both images for vulnerabilities and secrets. It also scanned source files for secrets. The vulnerability database was updated at 2026-12-05 19:07:50 UTC. The final scans reported no known vulnerabilities at any severity and no detected secrets. Both images have saved CycloneDX package inventories. These findings apply to the scanned IDs and database date, not future rebuilds.

Initial scans found affected BusyBox, OpenSSL, `x/text`, HTTP, and authentication dependencies. Updated OS locks and Go dependencies removed the applicable findings. The independent worker no longer imports API authentication code, which also removes unnecessary runtime dependencies. No findings were suppressed.

The operator explicitly approved disabled Chromium sandbox protection on Fargate. This is an exception to the original requirement, not a passed sandbox-protection check. The default remains enabled. Local browser fixtures used the approved disabled mode. The reader does not disable same-origin checks, certificate validation, or site-isolation settings.

## Functional checks

The following checks passed:

- Go format, migration version uniqueness, and 17 Python verification tests.
- `go vet ./...`, Staticcheck 0.8.2, and `go test -race ./... -count=1`.
- Non-root image execution, read-only executable paths, CA certificates, time-zone data, Chromium, PDF tools, command help, and missing configuration.
- Local PDF parsing fixtures in the ingestion image.
- Browser request limits, redirects, denial and challenge handling, invalid responses, cancellation, failed startup, and temporary-profile cleanup.
- Private-record PostgreSQL isolation, queue coalescing, leases, source locks, and stale-publication tests.
- Independent worker claims without an API process, paused-source outcomes, empty-queue success, and canceled execution.
- The existing synthetic CI tax job, repeated 25 times in a separate disposable database. Each run exercises the four-file job, retained input checks, publication, and repeated-content behavior.
- SIGTERM while worker startup waits for a database response. The worker exited successfully without a forced kill.
- Verification-runner failure paths: failed Docker commands return nonzero, invalid arguments return status 2, and failed fixture work stops the runner.

The browser startup failure test found a cleanup hang in the existing library wait path. The reader now cancels its parent context and waits only for browser contexts that reached allocation. Container and race tests cover the corrected path.

## Repeat builds

Forced rebuilds of each compile stage ran without network access and produced matching executable SHA-256 hashes:

| Executable | SHA-256 |
| --- | --- |
| `landman` | `2cfbe8606ea67609cb11765f1f69d8c41376f2d00e752c84f086e827c05067f6` |
| `property-records` | `f97539e3378d3b23d6660a0e83d43a5286db32f766b6f87d95fa49f30a41f099` |

Verified modules are retained in the builder layer. A disposable module-cache mount is not a prerequisite for compilation. Full image byte identity is not claimed because package installation can create timestamps.

## Local measurements

| Check | Observed result | Limit |
| --- | --- | --- |
| Empty worker container | 0.525 seconds | Includes local container creation, database work, and exit. Images were already present. Not Fargate startup. |
| Browser and record fixture suite | 20.20 seconds | Includes synthetic browser and database tests, not one production request. |
| Browser container samples | Maximum observed 169.7 MiB and 190.41% CPU across 11 samples | About 1.90 CPU cores in the Docker sample. Samples do not establish actual peaks. |
| Synthetic tax suite | 7.09 seconds for 25 golden tests | Includes repeated job executions and test setup. Not a countywide import. |
| First tax import within each golden test | 62.8–110.2 ms | Small checked-in fixture data. |
| Tax container samples | Maximum observed 10.66 MiB and 20.70% CPU across four samples | Excludes PostgreSQL's CPU and memory. Samples do not establish actual peaks. |

Browser execution dominates these small application fixtures. The browser image also has much more data to download than the ingestion image. Download time was not measured. Database spatial work, representative county imports, production website memory use, and API/database contention remain unmeasured. Test those stages on the selected AWS resources before sizing or enabling schedules.

## Saved evidence and deployment limits

Logs, image metadata, scan reports, package inventories, executable comparisons, and resource samples are in the ignored `artifacts/verify/fargate-images/` directory. Use the commands in [the image guide](README.md) to repeat the checks. The local receipts are not a production readiness certificate.

Independent ECS task launches, EventBridge calendars, failed-launch recovery, secret injection, persistent ingestion evidence, and tax/FEMA input delivery still require deployment work. The API change must not be deployed before independent property-record execution and recovery are available. Do not run both the application scheduler and EventBridge for the same source jobs.
