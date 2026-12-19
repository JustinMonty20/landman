mock_provider "aws" {
  mock_data "aws_caller_identity" {
    defaults = { account_id = "123456789012" }
  }
}

run "private_state" {
  command = apply

  override_resource {
    target = aws_s3_bucket.state
    values = {
      id  = "landman-state-123456789012-us-east-2-an"
      arn = "arn:aws:s3:::landman-state-123456789012-us-east-2-an"
    }
  }

  assert {
    condition = (
      output.state_bucket == "landman-state-123456789012-us-east-2-an" &&
      aws_s3_bucket.state.bucket_namespace == "account-regional" &&
      !aws_s3_bucket.state.force_destroy &&
      aws_s3_bucket_versioning.state.versioning_configuration[0].status == "Enabled" &&
      one(aws_s3_bucket_server_side_encryption_configuration.state.rule).apply_server_side_encryption_by_default[0].sse_algorithm == "AES256"
    )
    error_message = "Use a separate encrypted, versioned bucket without forced deletion."
  }

  assert {
    condition = (
      aws_s3_bucket_public_access_block.state.block_public_acls &&
      aws_s3_bucket_public_access_block.state.ignore_public_acls &&
      aws_s3_bucket_public_access_block.state.block_public_policy &&
      aws_s3_bucket_public_access_block.state.restrict_public_buckets
    )
    error_message = "Block all public access to state."
  }

  assert {
    condition = alltrue([for rule in jsondecode(aws_s3_bucket_policy.state.policy).Statement :
      rule.Effect == "Deny" && rule.Principal == "*" && rule.Action == "s3:*" &&
      rule.Condition.Bool["aws:SecureTransport"] == "false" &&
      toset(rule.Resource) == toset([aws_s3_bucket.state.arn, "${aws_s3_bucket.state.arn}/*"])
    ]) && length(jsondecode(aws_s3_bucket_policy.state.policy).Statement) == 1
    error_message = "Deny unencrypted connections to the state bucket and its objects."
  }
}

run "reject_other_regions" {
  command = plan
  variables {
    aws_region = "us-east-1"
  }
  expect_failures = [var.aws_region]
}
