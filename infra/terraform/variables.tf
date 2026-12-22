variable "aws_region" {
  description = "AWS Region for Landman resources."
  type        = string
  default     = "us-east-2"
  nullable    = false

  validation {
    condition     = var.aws_region == "us-east-2"
    error_message = "Use us-east-2, the selected Region for Landman."
  }
}

variable "billing_alert_email" {
  description = "Email address for AWS Budgets actual-spend alerts."
  type        = string
  default     = "landmangis@gmail.com"
  sensitive   = true

  validation {
    condition     = var.billing_alert_email == null ? false : can(regex("^[A-Za-z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)+$", var.billing_alert_email))
    error_message = "Provide a valid billing alert email address."
  }
}
