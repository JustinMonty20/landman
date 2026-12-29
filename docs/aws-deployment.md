# Landman AWS deployment

Landman will use one persistent AWS environment named `dev` for development and testing. Production will be separate. This document records the target design. See [application architecture](ARCHITECTURE.md) for current behavior.

**Deployment status.** The [Terraform state bucket](../infra/terraform/bootstrap/README.md) is active. State migration and lock checks passed. Recovery from a previous state version remains unverified. The [application Terraform root](../infra/terraform/README.md) manages the project budget, two private S3 buckets and the private `landman` container registry repository. The workers have not run on Fargate.

## Dev storage and worker images

The two application buckets use short names in the global namespace. Both store data in `us-east-2`. Live checks confirmed public access blocking, bucket owner control, HTTPS enforcement, S3-managed encryption and versioning. The two empty application buckets with longer names were removed. The state bucket retained its original name.

- **`landman-dev-frontend`** is for the static Svelte build and offline page. The bucket does not serve the application yet. CloudFront access remains pending.
- **`landman-dev-data`** is for county files. Reserve `tax-input/union/<batch-id>/` for the [planned tax trigger](../plans/tax-data-ingest.md#approved-aws-upload-triggered-tax-ingestion). Keep FEMA files and retained evidence outside that prefix. Tax and FEMA commands still require local paths. No upload starts an import.

The private Amazon Elastic Container Registry (ECR) repository `landman` contains these `linux/amd64` images. Tags are immutable. The tag suffix identifies the local image, not a Git commit. Use the registry digest to select exact image content.

| Worker image tag | ECR digest |
| --- | --- |
| `ingestion-8d69a239fc83` | `sha256:216c01ac8ad430ad76dd5ffb349a36cc930c74e81fe65c61f8b9409bd113da6f` |
| `property-records-ac2cd6e948c5` | `sha256:eba6e90a0ebf2719d669c34e98533e80b0a0e44ea7935dadec473ee476a30101` |

Local scans found no secrets or known vulnerabilities. Both ECR scans completed without findings at publication. The [earlier local verification report](../containers/VERIFICATION.md) lists different image IDs. The published browser worker predates a browser process change on `main`. Verify the selected revision before release. Publication does not verify task permissions, network access, image downloads on Fargate or job completion.

## Infrastructure controls

Use AWS profile `landman` and selected Region `us-east-2` in Ohio. Use `us-east-1` only for required dependencies of global services such as CloudFront. Keep all application data in the selected Region.

1. Use Terraform to create the state bucket before application resources. Require a private, encrypted, versioned bucket with deletion protection. Obtain explicit approval for the initial creation and state migration.
2. Store bootstrap state and application state under separate S3 keys. Bootstrap state tracks the state bucket itself. Verify native S3 locking, lock release, and recovery of a previous version. Restrict state access to authorized operators.
3. Review the exact saved Terraform plan for each change. Obtain manual operator approval before applying it. A changed plan requires new approval. Keep credentials, state, and saved plans outside Git.
4. Store application secrets as standard `SecureString` parameters in AWS Systems Manager Parameter Store. Use the default AWS-managed key. Restrict each workload to its own parameters. Keep secret values out of Terraform state, images, and logs.

## Hosting decisions

Use two EC2 virtual machines (VMs) with minimal Debian 13 on ARM64. These are initial test sizes.

| Host | Initial size | Responsibility |
| --- | --- | --- |
| `landman-dev-api` | `t4g.small`, 2 GiB | Run the HTTPS proxy and Go API. Stop this VM independently. |
| `landman-dev-db` | `t4g.medium`, 4 GiB | Keep self-managed PostgreSQL 18 and PostGIS available while the API is off. |

Verify ARM64 binaries and database extensions before importing data. Compare the candidate PostGIS version with the [local PostGIS 3.6 image](../docker-compose.yml). Test migrations and spatial results before accepting a version change. There is no automatic database standby.

```mermaid
flowchart LR
    User[Browser] --> CDN[CloudFront]
    CDN --> Static[Private S3 frontend and offline page]
    CDN --> Proxy[HTTPS proxy on API VM]
    Proxy --> API[Go API]
    API --> DB[(Private PostgreSQL and PostGIS)]
    Calendar[EventBridge Scheduler] --> Jobs[Fargate ingestion]
    Calendar --> Browser[Property record worker on Fargate]
    Tax[Private S3 tax batches] --> Events[EventBridge rule]
    Events --> Check[Lambda readiness check]
    Check --> DB
    Check --> Jobs
    Jobs --> Evidence[Private source evidence]
    Jobs --> DB
    Browser --> DB
    Reminder[Independent reminder worker] --> DB
    Reminder --> SMS[Buyer SMS]
    DB --> Backup[Private database backups]
    Slack[Slack commands] --> Control[Independent VM control]
    Midnight[Midnight schedule] --> Control
    Control -->|Power state| VM[API VM]
    VM -->|Hosts| Proxy
```

### Administration and VM operation

Create a new Tailscale network for the operator workstation and both VMs. Restrict SSH and administrative database access to authorized devices. Do not expose SSH or PostgreSQL to the internet. Keep application traffic on private AWS routes. Verify outbound connectivity and eligibility for the Personal plan before relying on free access. One developer does not establish noncommercial use.

Accept `/landman start`, `/landman stop`, and `/landman status` only from the authorized Slack identity. Verify the request signature and reject stale requests. Keep the command handler independent of the API VM. Report VM state separately from API health. Stop only the API VM at midnight in `America/New_York`. Follow daylight saving changes. Do not alert on an intentional stop.

### Browser and network access

The operator registered `landmangis.com` with Cloudflare. Use `dev.landmangis.com` for the browser. Reserve `dev.api.landmangis.com` for the private API origin. Do not publish a direct path to the VM. Reserve `landmangis.com` and `api.landmangis.com` for production. Verify DNS, certificates, the application origin, and the Google callback before release.

Test a CloudFront VPC origin to reach the private API VM. Verify the hostname and trusted certificate on the connection from CloudFront to the proxy. The browser certificate does not secure that connection. Keep API inbound access closed until the origin and its restricted security group rule are ready.

- Serve the static Svelte build from a private S3 bucket through CloudFront. Permit CloudFront to read only frontend objects. Keep the offline page available when the API VM stops.
- Use one HTTPS browser origin. Route `/auth/*` and `/api/*` to the VM proxy. Forward the required cookies, query strings, methods and origin headers. Preserve the expected application host. Disable shared caching for both paths. Never replace API errors with successful HTML responses. Meet the [login requirements](application-login.md), including the exact Google callback URL.
- Keep the Go listener on `127.0.0.1:8080`. Before release, verify the proxy certificate, restrict direct origin access and test the origin address after a VM restart. Verify sign-in, private reads, writes and logout with two users. Reject requests from an incorrect origin.
- Use private database addresses and a stable internal database name. Permit database connections only from authorized workloads and maintenance sessions. Require encrypted connections and separate database credentials for each workload. Keep data on a separate encrypted EBS disk. Protect it from deletion when replacing the VM.
### Development network (deployed, forwarding and restart tested)

The original `t4g.nano` ran out of memory during installation of `nftables`, the Linux packet filter. A new `t4g.micro` with 1 GiB of memory replaced it. The boot log showed that installation completed and the startup script enabled `landman-nat.service`. Both EC2 health checks passed. The instance retained the public IPv4 address. Both private subnets route IPv4 traffic to the new network interface.

**Live connectivity test.** Terraform launched one temporary EC2 client in each private subnet. Neither client had a public IPv4 address or an instance role. Their security group permitted outbound HTTPS only. Terraform stopped the NAT instance and started it again while both clients continued to send requests.

- **IPv4.** Both clients reached `checkip.amazonaws.com` through the retained NAT address before and after the restart. Each client recorded four failed requests during the interruption. Forwarding resumed without manual repair.
- **IPv6.** Both clients received HTTP 403 from the Regional AWS Security Token Service over IPv6, including while the NAT instance was stopped.
- **S3.** Both clients sent unsigned `HEAD` requests to the private data bucket over IPv4 and IPv6. S3 returned HTTP 403 and a request ID in all 29 test cycles. This confirms connectivity and denial of anonymous access. It does not verify access with workload credentials.
- **Cleanup.** Terraform removed the clients, their disks and the temporary security group. Both EC2 status checks passed for the NAT instance. The final Terraform plan showed no changes. This test did not measure workload capacity.

The [network configuration](../infra/terraform/network.tf) uses both IPv4 and IPv6 in `10.10.0.0/16` and an AWS-assigned IPv6 block. Each subnet has a distinct IPv6 /64. Check for address conflicts with operator networks before deployment.

| Subnets | IPv4 ranges in zones `us-east-2a` and `us-east-2b` | Use |
| --- | --- | --- |
| Public | `10.10.1.0/24`, `10.10.2.0/24` | Internet gateway. Assign temporary public IPv4 addresses only to tasks that need them. |
| Private | `10.10.11.0/24`, `10.10.12.0/24` | API, database and tax Lambda. No public IPv4 addresses. |

- **IPv4.** One instance in the first public subnet performs network address translation (NAT). It uses the retained public IPv4 address. Both private subnets depend on this instance for external IPv4 access. A second subnet does not provide automatic recovery. Allow for cross-zone transfer charges.
- **IPv6.** Use an outbound-only internet gateway for private subnets. Use a dual-stack S3 gateway endpoint for both subnet groups. Verify client address selection, not only DNS records. Keep IPv4 available for services without IPv6.
- **Access.** The [security groups](../infra/terraform/network_access.tf) permit PostgreSQL only from the API, ingestion, property-record and tax Lambda groups. They do not open SSH or public database ports. HTTP and HTTPS port rules do not restrict destination names. Test Tailscale relay access before relying on it for maintenance. Keep Google sign-in restricted to invited users. Future agent access requires separate authorization.
- **Deployment checks.** Confirm the paid plan and project identity before the live plan. Verify private routes for Lambda to PostgreSQL and access to S3 and ECS for task launch. Test Google login, updates, Tailscale, backups and IPv4 and IPv6 access separately. Repeat the forwarding test after NAT changes. Check CPU credits and memory under load before enabling workloads. Do not treat a successful Terraform apply as proof of connectivity.

### Work that must continue when the API VM stops

- Store both images in one private ECR repository, `landman`. Use distinct immutable tags, such as `ingestion-a1b2c3d` and `property-records-a1b2c3d`. Deploy by digest, the identifier for exact image content. Scan each push. Separate image download permissions from application permissions.
- Use independent EventBridge calendars for scheduled jobs. Do not run the application scheduler for the same jobs. Preserve [job IDs, deadlines and overlap rules](union-jobs.md). Use `jobs.Runner.Run` for ingestion. Do not use task disk for retained evidence. Verify persistent storage and replay for each source before enabling its schedule.
- Follow the [tax batch design](../plans/tax-data-ingest.md#approved-aws-upload-triggered-tax-ingestion). Wait for four complete files in one batch. Claim exact object versions in PostgreSQL before launching `union.tax`. Recover lost events and interrupted launches. Verify that duplicate events do not repeat publication. Keep tax input separate from retained evidence.
- Start the [property-record worker](private-property-records.md) for requests and scheduled work. Recover queued work and expired leases. Verify these paths before deploying the API. Limit the [Chromium sandbox exception](../containers/README.md) to this worker. Keep private observations in PostgreSQL.
- Keep reminders independent of the API. The [current simulation](parcel-follow-up-stubs.md) does not send messages. Meet the [buyer reminder requirements](../plans/parcel-favorites-board.md): verified US destination, one segment, submission within 60 seconds under normal conditions and a one-hour outage limit. Never automatically repeat a provider attempt. Email does not replace SMS. Do not contact parcel owners.
- With the API VM stopped, test scheduled imports, a complete tax batch, a due property refresh and a controlled reminder. Verify database outcomes, not just task starts. Alert on missed runs, failed launches, stalled work and failed backups. Exclude private records and credentials from logs.

## First environment: fresh ingestion

**First launch requires a migration exception.** Every [fresh-baseline migration](database-migrations.md) rejects downgrade. The initial schema cannot pass the [lossless rollback check](#migration-approval-and-recovery). Before applying it, obtain explicit operator approval for an exception and a separate recovery procedure. Never attempt automatic baseline downgrade. The baseline does not upgrade an existing database from the former migration chain.

Start with an empty PostgreSQL database. Apply the approved schema migrations. Do not restore a workstation backup, replay earlier captures, or copy private user data. Use only the reference data that migrations require. Verify that no imported parcels, source history or user records exist before the first job.

Run the first full import as part of the initial dev launch, after explicit approval. Do not repeat this initialization on later application releases. Start with parcels. Verify parcel publication before starting jobs that depend on parcel IDs. Obtain fresh inputs through each approved source path. For file-based sources, use operator-supplied files. For Union tax, verify the four-file upload workflow. Do not substitute an automated county download.

The aggregate import does not calculate vacancy tiers. The assessment job uses stored parcel, structure, and appraisal evidence. No external policy file is necessary. Run `./landman run union.gis.vacancy_assessments` separately. Verify [source admission and tier results](vacancy-admission.md). Report unknown tiers as incomplete evidence.

Record the input origin, job and attempt IDs, capture IDs where available, source and published counts, rejected records, elapsed time, peak memory and disk growth. Verify completeness and derived results before enabling recurring jobs. Keep missing or denied sources visible as incomplete. A successful individual job does not prove that the entire initial import works.

Use backups from this environment for recovery tests. A restore test does not satisfy the fresh ingestion requirement.

After launch, let the end user evaluate the data before setting recurring import schedules. Review weekly and once-every-two-weeks intervals with the user. Select a separate schedule for each scheduled source. Leave these schedules disabled until the review. Keep Union tax ingestion upload-triggered.

## Import retries and operational logs

Retry a temporary import failure only when repeating the operation is safe. Wait 5 minutes before the first retry and 30 minutes after the next failure before the final retry. Respect source limits, job deadlines and overlap rules. Preserve the original input identity. Do not automatically retry access denials, invalid data or uncertain publication outcomes. Alert `#landman-alerts` when retries fail or operator action is necessary. This rule does not apply to message delivery.

Retain routine application and infrastructure logs for 30 days. Send operational updates to Slack only: imports to `#landman-ingestion`, infrastructure and backups to `#landman-infra`, and releases to `#landman-deploys`. Send urgent failures to `#landman-alerts`. Log retention does not change source evidence, backup or release retention.

## Source evidence

Keep raw source evidence in private S3 storage without an expiration date. Reuse verified identical content where the source permits it. Keep a separate record for each capture, including its source, time, digest and retained object version. Never discard capture history when reusing bytes. Track stored bytes by source, including historical versions. Review retention after measuring growth and cost. This policy does not extend the 14-day database backup window or change private property-record storage.

## Application releases

Let the operator start a release on demand. A merge to `main` does not deploy the application. The execution platform remains open. Infrastructure changes require separate approval.

- **Scope.** Release all components or select the frontend, API, ingestion worker, or property-record worker. Keep unselected components at their current versions.
- **API power.** Record the initial VM state. If the VM is off, start it for deployment and health checks. Stop it after the checks, even on failure. Leave an active VM running. Respect the midnight cutoff and later operator commands.

Keep the five most recent successful releases per component, plus any active version. Use GitHub Releases for API binaries, frontend builds, and manifests. Record the commit, checksums, migration versions, and ECR image digests. Retain the corresponding images in ECR.

For updates, verify that the previous release is available before deployment. On the first deployment there is no previous version. If it fails, stop affected processes and alert the operator. Preserve the database for diagnosis.

### Migration approval and recovery

Before changing any component, test the exact migration sequence on a disposable database. Apply the forward migrations, exercise representative writes, then reverse the migrations in reverse order. Compare schema, data and application behavior with the expected results. Verify that rollback preserves both existing data and new writes. Reject the release if any step lacks evidence of lossless reversal. Only an explicit operator exception with a separate recovery procedure can waive this requirement. Never automate an unsafe reversal.

Show pending migrations, backup status, rollback evidence and compatibility results for all components. Pause for explicit migration approval. Record the starting schema version. Use one migration process. Verify the target version before continuing.

If an update fails during deployment or health checks, use this sequence:

1. Stop affected writers, including background jobs. Verify the actual schema and rollback conditions.
2. If the database state is uncertain or an exception applies, stop and alert the operator. Never restore a backup automatically.
3. Automatically reverse only verified migrations applied by this release, in reverse order to the starting version. If reversal fails, stop and alert the operator.
4. Verify the schema and data. Automatically restore the previous versions of the affected applications. If no migration ran, restore only the applications.

Verify recovery before restoring the API VM power state. Report results to `#landman-deploys` and unresolved failures to `#landman-alerts`.

## Monthly cost model

Planning example in USD for Ohio. Use 730 hours per month and 30 days of API use. These are estimates, not a billing limit. Recheck rates, project eligibility and measured usage before deployment.

| Item | Assumption | USD/month |
| --- | --- | ---: |
| Database compute | 730 hours at $0.0336 | 24.53 |
| API compute | 240 hours at $0.0168 | 4.03 |
| NAT compute | 730 hours at $0.0084 | 6.13 |
| EBS gp3 disks | 50 GB data, two 10 GB boot disks and one 8 GB NAT disk at $0.08/GB | 6.24 |
| Public IPv4 | One retained address at $0.005/hour | 3.65 |
| Fargate Linux x86 | About 40 vCPU-hours and 85 GB-hours | 2.00 |
| S3 Standard | 161 GB including 50 GB of backups at $0.023/GB | 3.70 |
| ECR | 5 GB at $0.10/GB | 0.50 |
| Monitoring | Planning allowance | 2.00 |
| **Total** | **Before exclusions** | **52.78** |

At 730 hours the API costs $12.26. Stopping it for 490 hours saves $8.23 in compute. Disks and retained addresses still cost money. A managed NAT gateway would cost $32.85 per month plus $0.045 per GB processed, before address and transfer charges. It would replace the NAT instance and its disk. The IPv6 outbound-only gateway and S3 gateway endpoint have no additional gateway fees.

Exclude taxes, CPU credit charges, task addresses, network transfer, requests, endpoint fees, extra backup versions, domain, messaging, provider fees and usage above free allowances. Do not assume CloudFront plan eligibility or apply temporary credits. The monthly dev budget is $65. Send billing alerts by email only, at $52 and $65. An alert does not stop spending.

Rate references: [EC2](https://aws.amazon.com/ec2/pricing/on-demand/), [EBS](https://aws.amazon.com/ebs/pricing/), [VPC](https://aws.amazon.com/vpc/pricing/), [Fargate](https://aws.amazon.com/fargate/pricing/), [S3](https://aws.amazon.com/s3/pricing/), [ECR](https://aws.amazon.com/ecr/pricing/) and [CloudFront](https://aws.amazon.com/cloudfront/pricing/).

## Database backup and recovery procedure

Assign an operator for patching, disk growth, backups, and recovery. Retain 14 days of backups. Limit data loss to 24 hours. Aim to restore service in 8 hours. The maximum is 12 hours. Do not enable automatic deletion without approval.

1. Automate daily PostgreSQL backups. Store complete recovery sets in private encrypted storage separate from the database disk, source evidence, and Terraform state. Record software versions, configuration, and encryption key references. Include any write-ahead log files required to restore each backup. Continuous point-in-time recovery is not a dev requirement.
2. Verify each backup. Monitor the age of the latest usable recovery point. Alert on failed backups, a risk of exceeding 24 hours, or low disk space. Test restoration before dev acceptance and after changes to backup tools or database versions.
3. Stop writers, schedules, and notification delivery. Preserve the original disk and pending events. Select the latest verified backup before the fault. Restore it on an isolated VM with matching PostgreSQL and PostGIS versions.
4. Verify schema versions, spatial queries, parcel counts, private access controls, source references and job history. Compare queued work with external task and message records. Do not resend messages with unknown outcomes. Record elapsed time and lost changes. A source replay cannot restore private notes or sessions.
5. After approval, direct clients to the verified database. Test reads before allowing writes. Resume workers and schedules once. Monitor errors and confirm new backups. Keep the old disk isolated until removal is approved. After new writes, reconcile changes before any reversal.

## Dev acceptance after launch

Require evidence for every check before declaring dev operational. Record failures and incomplete checks separately. Dev acceptance does not replace V1 release checks.

- [ ] Verify fresh ingestion from an empty migrated database, source completeness and derived results.
- [ ] Verify sign-in, map use and parcel discovery with the imported data.
- [ ] Verify independent jobs and the offline page with the API VM stopped. Use controlled test runs without enabling recurring imports before user review.
- [ ] Test authorized Slack start, stop and status commands. Reject unauthorized requests. Verify alerts reach the correct channels.
- [ ] Verify automatic API shutdown at midnight Eastern time (`America/New_York`), including daylight saving changes.
- [ ] Time an isolated database restore. Verify the 12-hour recovery and 24-hour data loss limits.
- [ ] Test application rollback and lossless migration reversal. Verify that unsafe releases are blocked.
- [ ] Verify private database and bucket access, restricted administration, origin protection and secret handling.
- [ ] Measure resource use and compare projected monthly costs with the $65 budget. Verify both billing alerts.

## Review after deployment

Measure idle database memory, peak import memory, API memory during map use, and simultaneous import and browsing demand. Record CPU credits, disk growth, disk latency, import duration, API response times and actual charges. Test representative county data only with explicit approval. Compare results with [V1 release checks](../plans/v1.md) and existing job limits.

Keep separate VMs while independent VM shutdown is required. Sharing a VM would save about $4.03 in monthly compute at the example runtime only if the same database size remains sufficient. Stopping the API process on a shared VM does not stop VM charges.

If the operator accepts shared failure risk and withdraws the independent shutdown requirement, test the proxy and API as separate services on the database VM. Keep PostgreSQL private. Verify resource limits, authentication, background jobs and origin restrictions before changing CloudFront. Keep the old API VM for reversal. Restore its origin if checks fail. Retire it only after approval. Reverse the process to separate the API again. Neither move requires copying database data if the database host stays in place.

**Remaining checks before deployment.** Verify the proxy origin, network routes, backup storage, and cost assumptions. Confirm the reminder runtime, sender registration, consent, and service access before enabling delivery. This document does not authorize an AWS change, a live import, or a release.
