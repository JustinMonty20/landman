# Landman Terraform

Terraform defines infrastructure in code. This directory is the AWS configuration root for Landman. Keep it in this repository with the application code.

## Current scope

This configuration declares the AWS provider, the default Region `us-east-1`, and default resource tags. It declares no resources or data sources. It does not deploy the application or change an AWS account.

Networking, database hosting, API hosting, S3 buckets, CloudFront, ingestion tasks, SMS, and remote state storage are not implemented.

## Initialize and validate

Install Terraform 1.10 or newer, below version 2. Run these commands from the repository root:

```sh
terraform -chdir=infra/terraform init -input=false
terraform -chdir=infra/terraform fmt -check -recursive
terraform -chdir=infra/terraform validate
```

Initialization downloads the provider and creates the dependency lock file. These commands need access to the Terraform Registry. They do not need AWS credentials and do not create AWS resources.

Commit `.terraform.lock.hcl`. It records the selected provider version and package checksums. Do not edit it manually. To use the committed selection, initialize with `-lockfile=readonly`. Review provider updates before committing a changed lock file.

## Credentials and state

No remote backend is configured. Terraform therefore uses local state by default. A state file records the resources that Terraform manages. It can contain secrets.

Do not apply resources until remote state storage and locking are configured and reviewed. State storage is separate from the application's source-evidence storage.

Use an AWS profile or an assumed IAM role for future AWS operations. IAM controls AWS access. Do not put access keys, passwords, or other secrets in Terraform configuration, variable files, or Git.

The local ignore file excludes provider downloads, state files, variable files, backend settings, saved plans with a `.tfplan` extension, and crash logs. Use that extension for saved plans. Do not rely on file exclusions as a substitute for access controls.

The application root `.env` is not a Terraform input. Do not copy it into this directory.

## Next work

Select the database runtime and resource sizes before adding deployment resources. Keep the database available when the API is stopped. Preserve independent ingestion and SMS execution. Keep CloudFront available for the offline page.

This initial configuration does not select a database runtime, provision a state bucket, or authorize an apply.
