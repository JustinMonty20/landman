terraform {
  backend "s3" {
    key          = "landman/bootstrap/terraform.tfstate"
    region       = "us-east-2"
    profile      = "landman"
    encrypt      = true
    use_lockfile = true
  }
}
