mock_provider "aws" {
  mock_resource "aws_vpc" {
    defaults = { ipv6_cidr_block = "2001:db8:100::/56" }
  }
}

run "private_dev_storage" {
  command = apply

  override_resource {
    target = aws_s3_bucket.application["short-data"]
    values = {
      id  = "landman-dev-data"
      arn = "arn:aws:s3:::landman-dev-data"
    }
  }

  override_resource {
    target = aws_s3_bucket.application["short-frontend"]
    values = {
      id  = "landman-dev-frontend"
      arn = "arn:aws:s3:::landman-dev-frontend"
    }
  }

  assert {
    condition = alltrue([for key, bucket in aws_s3_bucket.application :
      bucket.tags["Environment"] == "dev" &&
      bucket.tags["Purpose"] == (endswith(key, "frontend") ? "svelte-frontend" : "county-data") &&
      !bucket.force_destroy
    ])
    error_message = "Keep dev tags and disable forced deletion for every bucket."
  }

  assert {
    condition = length(aws_s3_bucket.application) == 2 && alltrue([for name in ["frontend", "data"] :
      aws_s3_bucket.application["short-${name}"].bucket == "landman-dev-${name}" &&
      aws_s3_bucket.application["short-${name}"].bucket_namespace == "global"
    ])
    error_message = "Use the two short bucket names in the global namespace."
  }

  assert {
    condition = alltrue([for name, bucket in aws_s3_bucket.application :
      aws_s3_bucket_public_access_block.dev[name].bucket == bucket.id &&
      aws_s3_bucket_public_access_block.dev[name].block_public_acls &&
      aws_s3_bucket_public_access_block.dev[name].ignore_public_acls &&
      aws_s3_bucket_public_access_block.dev[name].block_public_policy &&
      aws_s3_bucket_public_access_block.dev[name].restrict_public_buckets &&
      aws_s3_bucket_ownership_controls.dev[name].bucket == bucket.id &&
      aws_s3_bucket_ownership_controls.dev[name].rule[0].object_ownership == "BucketOwnerEnforced"
    ])
    error_message = "Block public access and disable object ACLs on both buckets."
  }

  assert {
    condition = alltrue([for name, bucket in aws_s3_bucket.application :
      aws_s3_bucket_versioning.dev[name].bucket == bucket.id &&
      aws_s3_bucket_versioning.dev[name].versioning_configuration[0].status == "Enabled" &&
      aws_s3_bucket_server_side_encryption_configuration.dev[name].bucket == bucket.id &&
      one(aws_s3_bucket_server_side_encryption_configuration.dev[name].rule).apply_server_side_encryption_by_default[0].sse_algorithm == "AES256"
    ])
    error_message = "Enable versioning and S3-managed encryption on both buckets."
  }

  assert {
    condition = alltrue([for name, bucket in aws_s3_bucket.application :
      aws_s3_bucket_policy.dev[name].bucket == bucket.id &&
      length(jsondecode(aws_s3_bucket_policy.dev[name].policy).Statement) == 1 &&
      alltrue([for rule in jsondecode(aws_s3_bucket_policy.dev[name].policy).Statement :
        rule.Effect == "Deny" && rule.Principal == "*" && rule.Action == "s3:*" &&
        rule.Condition.Bool["aws:SecureTransport"] == "false" &&
        toset(rule.Resource) == toset([bucket.arn, "${bucket.arn}/*"])
      ])
    ])
    error_message = "Deny insecure requests to each bucket and its objects without adding access grants."
  }
}
