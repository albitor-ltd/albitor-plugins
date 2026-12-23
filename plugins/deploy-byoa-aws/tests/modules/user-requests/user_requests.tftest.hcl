mock_provider "aws" {
  mock_data "aws_caller_identity" {
    defaults = {
      account_id = "111122223333"
    }
  }
  mock_data "aws_iam_policy_document" {
    defaults = {
      json = "{\"Version\":\"2012-10-17\",\"Statement\":[]}"
    }
  }
}

mock_provider "archive" {}

variables {
  name_prefix              = "plantrain-preview"
  region                   = "eu-west-2"
  environment              = "preview"
  user_pool_id             = "eu-west-2_abcDEF123"
  user_pool_arn            = "arn:aws:cognito-idp:eu-west-2:111122223333:userpool/eu-west-2_abcDEF123"
  invite_only              = true
  groups                   = ["editors", "user-admins"]
  secrets_parameter_prefix = "/albitor/apps/plantrain/secrets/"
}

run "the_rule_matches_only_this_environments_request_names" {
  command = plan

  assert {
    condition     = jsondecode(aws_cloudwatch_event_rule.request.event_pattern).detail.name[0].prefix == "/albitor/apps/plantrain/secrets/ALBITOR_USER_REQUEST_preview_"
    error_message = "the rule filters on the request name prefix of this environment"
  }
  assert {
    condition     = !contains(jsondecode(aws_cloudwatch_event_rule.request.event_pattern).detail.operation, "Delete")
    error_message = "a delete (the function removing its own request) must not start the function"
  }
  assert {
    condition     = aws_lambda_function.this.environment[0].variables["APP_ENVIRONMENT"] == "preview" && aws_lambda_function.this.environment[0].variables["INVITE_ONLY"] == "true"
    error_message = "the function is told its environment and sign-up mode"
  }
}

run "an_environment_name_the_platform_cannot_write_is_refused" {
  command = plan

  variables {
    environment = "Dev"
  }

  expect_failures = [var.environment]
}

run "a_secrets_prefix_outside_the_apps_tree_is_refused" {
  command = plan

  variables {
    secrets_parameter_prefix = "/albitor/apps/plantrain/"
  }

  expect_failures = [var.secrets_parameter_prefix]
}

run "an_app_made_before_the_rename_keeps_its_dev_request_names" {
  command = plan

  variables {
    name_prefix = "plantrain-dev"
    environment = "dev"
  }

  assert {
    condition     = jsondecode(aws_cloudwatch_event_rule.request.event_pattern).detail.name[0].prefix == "/albitor/apps/plantrain/secrets/ALBITOR_USER_REQUEST_dev_" && aws_lambda_function.this.environment[0].variables["APP_ENVIRONMENT"] == "dev"
    error_message = "a stack whose environment is dev must still answer to dev request names"
  }
}
