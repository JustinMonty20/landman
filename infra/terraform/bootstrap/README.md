# Terraform remote state

The bootstrap root manages only the state bucket. The application root manages Landman resources. Use the `default` Terraform workspace in each root. Git worktrees share the same remote state. They are not separate environments.

| Root | S3 key |
| --- | --- |
| `infra/terraform/bootstrap` | `landman/bootstrap/terraform.tfstate` |
| `infra/terraform` | `landman/application/terraform.tfstate` |

Both roots require Terraform 1.10 or later, below version 2. Both use profile `landman`, Region `us-east-2`, encryption and [native S3 locking](https://developer.hashicorp.com/terraform/language/backend/s3). Terraform creates a `.tflock` object beside each state file during a locked operation. The locks are independent. No DynamoDB table is necessary.

## Before any live operation

Confirm the project identity, selected Region and existing state locations. Check other worktrees and automation. Stop concurrent operations. If the bucket or bootstrap state already exists, do not repeat initial creation. Locate the authoritative state first. Never overwrite an existing remote state with an empty or older copy.

Review access before deployment. For each authorized operator or automation role, permit `s3:ListBucket` on the bucket restricted to the required state and lock prefixes, `s3:GetObject` and `s3:PutObject` on its state and lock objects, and `s3:DeleteObject` only on its lock object. Version recovery needs separate restricted permissions to list and read versions. Do not grant deletion of state or versions. Keep bucket administration separate from application access. Grant no state access to application services. Public access blocks and the HTTPS policy do not limit existing administrative credentials. These permissions are an operational prerequisite, not IAM resources created by this root.

Obtain explicit approval before each AWS change. This includes bootstrap creation, migration and tests that write locks. Keep state, backup files and saved plans outside Git and logs. Use the [offline checks](../README.md#initialize-and-validate) for routine verification.

## First creation only

The S3 backend cannot initialize until the bucket exists. Use a protected temporary directory on encrypted storage for the initial local state. Set `secure_dir` to a private, persistent directory outside all repositories. Run from the repository root in one Bash shell. Keep the directory until remote recovery is verified. Do not use an automatic cleanup job.

```sh
umask 077
src=infra/terraform/bootstrap
local_root=$(mktemp -d "${secure_dir:?Select encrypted storage}/landman-bootstrap.XXXXXXXX") || exit 1
cp "$src"/{.terraform.lock.hcl,versions.tf,variables.tf,providers.tf,state.tf} "$local_root/" || exit 1
terraform -chdir="$local_root" init -lockfile=readonly -input=false &&
terraform -chdir="$local_root" plan -out=create.tfplan
```

The copy deliberately excludes `backend.tf`. Verify the plan shows only a new state bucket and its four controls: public access block, encryption, versioning and HTTPS policy. Reject unexpected names, replacements or deletions. After explicit approval only, run `terraform -chdir="$local_root" apply create.tfplan`. If interrupted, preserve the directory and inspect the actual state before retrying.

Verify the bucket owner, Region, access, encryption and versioning. Allow versioning to propagate before the first state write. Record the bucket name from `terraform -chdir="$local_root" output -raw state_bucket`. Set `bucket` to that verified name. Preserve an encrypted recovery copy of the local state before migration.

## Migrate the bootstrap state

After migration approval, copy the backend into the **same** local directory. Confirm that the destination key is empty. Review the interactive copy prompt. Do not force a copy.

```sh
cp "$src/backend.tf" "$local_root/" &&
terraform -chdir="$local_root" init -lockfile=readonly -migrate-state -backend-config="bucket=${bucket:?Set the verified bucket name}"
```

If migration fails, stop. Compare state lineage (the history identifier), serial number and resource IDs using a secure session. Do not publish the state. Preserve both copies until the authoritative one is known.

## Connect a clean worktree

Set `bucket` to the verified name. Use these commands only for roots with no existing local state or previous backend. If application state exists, back it up first. Use `init -migrate-state` in its original directory with the application backend and verified bucket after separate approval. Never use `-reconfigure` to skip a required migration.

```sh
terraform -chdir=infra/terraform/bootstrap init -lockfile=readonly -backend-config="bucket=${bucket:?Set the verified bucket name}" &&
terraform -chdir=infra/terraform init -lockfile=readonly -backend-config="bucket=$bucket"
```

Check `terraform -chdir=infra/terraform/bootstrap state list` against the five expected resources. Verify a bootstrap plan proposes no changes and uses the remote lock. Verify the current S3 state version and lock release. Test contention with a second client during a controlled locked operation. The second client must wait or report a lock error. Never bypass a lock. If a lock remains, confirm that the owning process stopped before requesting recovery approval.

Check the application plan independently. A new application state can remain empty until its first approved write. If Terraform proposes recreating existing resources, stop. Before accepting the setup, separately approve and test recovery of a previous S3 state version in an isolated location: preserve the current version, retrieve the prior version securely, and compare lineage, serial and resource IDs without logging state. Do not overwrite active state during this test. Actual restoration requires separate approval, stopped writers and reconciliation of real resources. Record the version IDs and outcome securely. After verification, secure the recovery copy and remove temporary local copies according to the approved retention policy. Do not delete the state bucket or expire versions automatically. Terraform `prevent_destroy` protects only plans that retain the resource declaration.
