# Landman Terraform

The application root declares the AWS provider but no application resources. The separate [bootstrap root](bootstrap/README.md) defines only a dedicated state bucket. Neither configuration deploys the application. Networking, database hosting, API hosting, application buckets, CloudFront, ingestion tasks and SMS remain unimplemented.

## Initialize and validate

Install Terraform 1.10 or newer, below version 2. For isolated offline verification with a trusted provider mirror, follow [verify-tfe](../../.agents/skills/verify-tfe/SKILL.md). It checks formatting, validates both roots with the committed provider locks, and runs mock tests without initializing the backend. Mock tests do not demonstrate deployed controls.

## Credentials and state

Both roots select profile `landman`, enforce Region `us-east-2`, and configure S3 encryption and native locking with separate state keys. State can contain secrets. Follow the [bootstrap and migration procedure](bootstrap/README.md) before the first application plan. State storage is separate from application storage. Never put credentials, state, or saved plans in Git.

The application root `.env` is not a Terraform input. Do not copy it into this directory. The local ignore file excludes Terraform state, provider downloads, variable files and saved plans, but is not a substitute for access controls.

## Next work

Review the bootstrap plan and obtain explicit approval for bucket creation, migration and live checks. Application changes require separate approval. Follow the [deployment design](../../docs/aws-deployment.md); this configuration does not authorize a deployment.

## Billing alerts
The application root defines one unfiltered AWS account cost budget of USD 65 per calendar month. It sends email for actual spend greater than 80% ($52) and 100% ($65). The budget includes account costs rather than filtering by project tags. AWS Budgets updates are delayed, thresholds can be crossed before notification, and email delivery is not guaranteed. Alerts do not cap charges or stop resources. Verify delivery and charges separately after authorized deployment.

Supply `billing_alert_email` as an operator-controlled Terraform input, for example through a protected, untracked variable file passed with `-var-file`. Do not put a real address in Git, shell history, logs, or shared plans. The address is not a secret from Terraform: it appears in state and may appear in plans and AWS Budgets. Restrict access to those artifacts and the AWS account. Validate the recipient and its ability to receive AWS emails before applying. The input is required and checked for a conventional email address; syntax validation cannot verify delivery.

References: [Terraform AWS budget resource](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/budgets_budget), [AWS Budgets management and update frequency](https://docs.aws.amazon.com/cost-management/latest/userguide/budgets-managing-costs.html).
