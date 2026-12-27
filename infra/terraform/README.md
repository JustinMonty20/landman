# Landman Terraform

The application root defines a monthly AWS budget, private S3 buckets and a private ECR repository for `dev`. The separate [bootstrap root](bootstrap/README.md) defines the state bucket and its controls. Neither root provisions application hosting.

## Worker images

Use the private `landman` repository for ingestion and property-record images. Use distinct immutable tags for each worker. Scan each push and deploy by digest, the identifier for exact image content. Verify scan results before deployment. Terraform does not push images or grant worker access.

No automatic cleanup is configured. Preserve the [required releases](../../docs/aws-deployment.md#application-releases) for each worker. A repository-wide count cannot protect each worker's active image.

## Application storage

The application buckets are `landman-dev-frontend` and `landman-dev-data` in `us-east-2`. Before removal, verify all object versions, pending uploads and client references. Obtain separate approval for deletion.

Use the frontend bucket for the static Svelte build. Use the data bucket for county files, including tax and FEMA inputs. Both buckets require HTTPS, block public access, and use S3-managed encryption and versioning. Previous versions can increase storage costs. No automatic expiration is configured.

This configuration does not deploy CloudFront, upload files, or start imports. The current commands still require local file paths. Reserve `tax-input/union/<batch-id>/` for the [planned tax trigger](../../plans/tax-data-ingest.md#approved-aws-upload-triggered-tax-ingestion). Keep FEMA files and retained evidence outside that prefix.

## Initialize and validate

Install Terraform 1.10 or newer, below version 2. For isolated offline verification with a trusted provider mirror, follow [verify-tfe](../../.agents/skills/verify-tfe/SKILL.md). It checks formatting, validates both roots with the committed provider locks, and runs mock tests without initializing the backend. Mock tests do not demonstrate deployed controls.

## Credentials and state

Both roots use the `landman` profile and Region `us-east-2`. Each root uses a separate key in the encrypted S3 bucket. Terraform locks each key during writes. Keep application data separate from state. Never put credentials, state, or saved plans in Git.

The application root `.env` is not a Terraform input. Do not copy it into this directory. The local ignore file excludes Terraform state, provider downloads, variable files and saved plans, but is not a substitute for access controls.

## Remote state status

The [bootstrap and migration procedure](bootstrap/README.md) is complete for `dev`. Both roots use remote state. The two-client lock test passed. Recovery from a previous bootstrap state version remains unverified. Do not repeat bootstrap. Obtain separate approval for live checks and each saved plan before you apply it. See the [deployment design](../../docs/aws-deployment.md).

## Billing alerts
The monthly budget covers the entire Landman AWS project, including untagged costs. AWS Budgets sends email when actual spending exceeds 80% ($52) and 100% ($65) of the $65 budget. Cost updates can be late. Alerts do not stop resources or limit charges. Verify reported costs and email delivery separately after deployment.

`billing_alert_email` defaults to `landmangis@gmail.com` and is marked sensitive to redact it from Terraform CLI output. To override it, set `billing_alert_email` in a protected file outside Git and supply it with `-var-file`. Keep custom addresses out of shell history and logs. Terraform still stores the address in state, and AWS Budgets shows it. Restrict access to state files and the AWS project. Terraform checks the address format only. Confirm that the recipient can receive AWS email.

References: [Terraform AWS budget resource](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/budgets_budget), [AWS Budgets management and update frequency](https://docs.aws.amazon.com/cost-management/latest/userguide/budgets-managing-costs.html).
