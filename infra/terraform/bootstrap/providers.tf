provider "aws" {
  region  = var.aws_region
  profile = "landman"

  default_tags {
    tags = {
      Project   = "landman"
      ManagedBy = "terraform"
    }
  }
}
