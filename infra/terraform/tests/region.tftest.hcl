mock_provider "aws" {}

variables {
  billing_alert_email = "billing@example.com"
}

run "selected_region" {
  command = plan
  assert {
    condition     = var.aws_region == "us-east-2"
    error_message = "Default to the selected Region."
  }
}

run "reject_other_regions" {
  command = plan
  variables {
    aws_region = "us-east-1"
  }
  expect_failures = [var.aws_region]
}
