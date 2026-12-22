mock_provider "aws" {}

run "monthly_cost_alerts" {
  command = plan
  variables {
    billing_alert_email = "billing@example.com"
  }
  assert {
    condition = (
      aws_budgets_budget.monthly_cost.budget_type == "COST" &&
      aws_budgets_budget.monthly_cost.limit_amount == "65" &&
      aws_budgets_budget.monthly_cost.limit_unit == "USD" &&
      aws_budgets_budget.monthly_cost.time_unit == "MONTHLY" &&
      length(aws_budgets_budget.monthly_cost.cost_filter) == 0 &&
      length(aws_budgets_budget.monthly_cost.filter_expression) == 0 &&
      length(aws_budgets_budget.monthly_cost.notification) == 2 &&
      toset([for n in aws_budgets_budget.monthly_cost.notification : n.threshold]) == toset([80, 100]) &&
      alltrue([for n in aws_budgets_budget.monthly_cost.notification :
        n.comparison_operator == "GREATER_THAN" && n.threshold_type == "PERCENTAGE" &&
        n.notification_type == "ACTUAL" &&
        toset(n.subscriber_email_addresses) == toset(["billing@example.com"]) &&
        n.subscriber_sns_topic_arns == null
      ])
    )
    error_message = "Use a monthly USD 65 cost budget with actual-spend email alerts at 80 and 100 percent."
  }
}

run "default_billing_alert_email" {
  command = plan
  assert {
    condition = (
      issensitive(var.billing_alert_email) &&
      var.billing_alert_email == "landmangis@gmail.com" &&
      length(aws_budgets_budget.monthly_cost.notification) == 2 &&
      alltrue([for n in aws_budgets_budget.monthly_cost.notification :
        toset(n.subscriber_email_addresses) == toset(["landmangis@gmail.com"])
      ])
    )
    error_message = "Default billing alerts to sensitive landmangis@gmail.com."
  }
}

run "reject_invalid_email" {
  command = plan
  variables {
    billing_alert_email = "not-an-email"
  }
  expect_failures = [var.billing_alert_email]
}

run "reject_null_email" {
  command = plan
  variables {
    billing_alert_email = null
  }
  expect_failures = [var.billing_alert_email]
}

run "reject_empty_email" {
  command = plan
  variables {
    billing_alert_email = ""
  }
  expect_failures = [var.billing_alert_email]
}

run "reject_whitespace_email" {
  command = plan
  variables {
    billing_alert_email = " billing@example.com "
  }
  expect_failures = [var.billing_alert_email]
}
