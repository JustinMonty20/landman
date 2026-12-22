terraform {
  backend "s3" {
    key          = "landman/application/terraform.tfstate"
    region       = "us-east-2"
    profile      = "landman"
    encrypt      = true
    use_lockfile = true
  }
}
