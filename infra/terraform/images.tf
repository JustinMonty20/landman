resource "aws_ecr_repository" "workers" {
  name                 = "landman"
  image_tag_mutability = "IMMUTABLE"
  force_delete         = false

  tags = {
    Environment = "dev"
    Purpose     = "worker-images"
  }

  image_scanning_configuration {
    scan_on_push = true
  }

  lifecycle {
    prevent_destroy = true
  }
}
