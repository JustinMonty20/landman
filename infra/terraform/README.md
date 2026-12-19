# Landman Terraform

The application root declares the AWS provider but no application resources. The separate [bootstrap root](bootstrap/README.md) defines only a dedicated state bucket. Neither configuration deploys the application. Networking, database hosting, API hosting, application buckets, CloudFront, ingestion tasks and SMS remain unimplemented.

## Initialize and validate

Install Terraform 1.10 or newer, below version 2. For isolated offline verification with a trusted provider mirror, follow [verify-tfe](../../.agents/skills/verify-tfe/SKILL.md). It checks formatting, validates both roots with the committed provider locks, and runs mock tests without initializing the backend. Mock tests do not demonstrate deployed controls.

## Credentials and state

Both roots select profile `landman`, enforce Region `us-east-2`, and configure S3 encryption and native locking with separate state keys. State can contain secrets. Follow the [bootstrap and migration procedure](bootstrap/README.md) before the first application plan. State storage is separate from application storage. Never put credentials, state, or saved plans in Git.

The application root `.env` is not a Terraform input. Do not copy it into this directory. The local ignore file excludes Terraform state, provider downloads, variable files and saved plans, but is not a substitute for access controls.

## Next work

Review the bootstrap plan and obtain explicit approval for bucket creation, migration and live checks. Application changes require separate approval. Follow the [deployment design](../../docs/aws-deployment.md); this configuration does not authorize a deployment.
