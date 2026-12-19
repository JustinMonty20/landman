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
