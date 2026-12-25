moved {
  from = aws_s3_bucket.dev["short-data"]
  to   = aws_s3_bucket.application["short-data"]
}

moved {
  from = aws_s3_bucket.dev["short-frontend"]
  to   = aws_s3_bucket.application["short-frontend"]
}

resource "aws_s3_bucket" "application" {
  for_each = {
    short-data     = "county-data"
    short-frontend = "svelte-frontend"
  }

  bucket           = "landman-dev-${trimprefix(each.key, "short-")}"
  bucket_namespace = "global"
  force_destroy    = false

  tags = {
    Environment = "dev"
    Purpose     = each.value
  }

  lifecycle {
    prevent_destroy = true
  }
}

resource "aws_s3_bucket_public_access_block" "dev" {
  for_each = aws_s3_bucket.application

  bucket                  = each.value.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_ownership_controls" "dev" {
  for_each = aws_s3_bucket.application

  bucket = each.value.id
  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "dev" {
  for_each = aws_s3_bucket.application

  bucket = each.value.id
  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

resource "aws_s3_bucket_versioning" "dev" {
  for_each = aws_s3_bucket.application

  bucket = each.value.id
  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_policy" "dev" {
  for_each = aws_s3_bucket.application

  bucket     = each.value.id
  depends_on = [aws_s3_bucket_public_access_block.dev]
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Sid       = "DenyInsecureTransport"
      Effect    = "Deny"
      Principal = "*"
      Action    = "s3:*"
      Resource  = [each.value.arn, "${each.value.arn}/*"]
      Condition = { Bool = { "aws:SecureTransport" = "false" } }
    }]
  })
}
