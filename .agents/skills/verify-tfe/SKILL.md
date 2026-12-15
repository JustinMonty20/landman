---
name: verify-tfe
description: Verify Landman Terraform changes, S3 state setup, and deployment readiness. Use before Terraform reviews, state migration, or application deployment.
---

# Verify Landman Terraform

Use the Terraform CLI. This skill does not require Terraform Enterprise. Verification does not authorize an AWS change.

## Local checks

1. Identify the target checkout and commit. Inspect `infra/terraform/README.md`, the changes, and each root. A root is a directory that Terraform initializes independently. Include `bootstrap/` when present. Check for new roots or file formats that the runner does not cover.
2. Inspect the Terraform files before execution. Require a pinned provider lock file per root. Require simulated providers for all tests, including provider aliases and nested modules. Stop for real providers in tests, external programs, remote modules, untrusted executables or unsupported inputs. The runner isolates local files and credentials. It is not a network sandbox.
3. From the target repository root, run `bash .agents/skills/verify-tfe/verify.sh`. Use a trusted local Terraform provider mirror. The runner uses `TF_MIRROR` if set. Otherwise it uses the application root's installed providers. If unavailable, report the missing prerequisite. Do not use a live backend to install providers.
4. Review all results. A missing test suite is not a test pass. On the initial provider-only branch, report validation only. On a resource branch require tests for each resource root. Treat a failed command or missing coverage as incomplete verification.

## Configuration review

- Check the `landman` profile, selected Region `us-east-2`, and rejection of other application Regions. Flag missing controls even when validation passes.
- For remote state, compare both backend blocks. Require distinct keys, native locking, encryption and the same verified bucket. Check versioning, public access blocks, HTTPS enforcement, deletion protection and separate access for administration. Never expose state, credentials or saved plans in output.
- For application resources, check one immutable `landman` image repository with scanning. Check private, encrypted, versioned frontend and tax storage. Confirm that frontend access excludes tax data. Verify transactional SMS settings and disabled email sending. Check every additional resource against its approved design.
- Review each changed assertion. Confirm that it would fail for an incorrect value. If the runner changes, test both successful and failing commands. Verify that failures return a nonzero status.

## Deployment review

Read `infra/terraform/bootstrap/README.md` when present. Verify the state bucket first, then migration, then application initialization. If the procedure or live evidence is missing, mark deployment readiness unverified. Do not run live commands as part of this skill. Even a plan can write a lock.

For operator-supplied evidence, verify the project, Region, workspace, state keys, versions and lock release. Require a second-client contention test for locking. Reconcile proposed additions, changes, replacements and deletions with the requested scope. Stop on unexpected actions or conflicting state. Require separate approval for live work. Never disable locking or force a state copy.

## Report

Give the revision, roots, CLI version, commands, test counts, failures and skipped checks. Separate local results from live evidence. Identify the next required approval. Do not report simulated tests as proof of deployed controls.
