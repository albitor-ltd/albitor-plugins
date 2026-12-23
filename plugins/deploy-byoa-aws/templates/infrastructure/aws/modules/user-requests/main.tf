# Applies the people requests the platform writes into the app's secret store. The platform holds no
# deploy identity and no user-pool call: it writes one parameter through the secret-provision role
# the account owner granted, and this function, in the app's own account, does the rest. The
# request contract is described at the top of handler/handler.py.

data "aws_caller_identity" "current" {}

locals {
  account_id    = data.aws_caller_identity.current.account_id
  request_name  = "${var.secrets_parameter_prefix}ALBITOR_USER_REQUEST_${var.environment}_"
  result_name   = "${var.secrets_parameter_prefix}ALBITOR_USER_RESULT_${var.environment}_"
  parameter_arn = "arn:aws:ssm:${var.region}:${local.account_id}:parameter"
  function_name = "${var.name_prefix}-user-requests"
  # Parameter Store change events carry the full name, with its leading slash.
  event_name_prefix = local.request_name
}

data "archive_file" "handler" {
  type        = "zip"
  source_file = "${path.module}/handler/handler.py"
  output_path = "${path.root}/.terraform/build/user-requests.zip"
}

resource "aws_iam_role" "lambda" {
  name = local.function_name
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "lambda.amazonaws.com" }
      Action    = "sts:AssumeRole"
    }]
  })
  tags = var.tags
}

resource "aws_iam_role_policy_attachment" "logs" {
  role       = aws_iam_role.lambda.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole"
}

# Read and remove this environment's requests, read the owner's address, write a result next to
# them. No wildcard beyond the per-request suffix, no GetParametersByPath. A SecureString under the
# AWS-managed alias/aws/ssm key needs no grant of its own.
data "aws_iam_policy_document" "ssm" {
  statement {
    sid       = "Requests"
    actions   = ["ssm:GetParameter", "ssm:DeleteParameter"]
    resources = ["${local.parameter_arn}${local.request_name}*"]
  }

  statement {
    sid       = "OwnerAddress"
    actions   = ["ssm:GetParameter"]
    resources = ["${local.parameter_arn}${var.secrets_parameter_prefix}ALBITOR_OWNER_EMAIL"]
  }

  statement {
    sid       = "Results"
    actions   = ["ssm:PutParameter"]
    resources = ["${local.parameter_arn}${local.result_name}*"]
  }
}

resource "aws_iam_role_policy" "ssm" {
  name   = "requests"
  role   = aws_iam_role.lambda.id
  policy = data.aws_iam_policy_document.ssm.json
}

# Exactly these calls on exactly this pool; never cognito-idp:*.
data "aws_iam_policy_document" "cognito" {
  statement {
    sid = "People"
    actions = [
      "cognito-idp:AdminAddUserToGroup",
      "cognito-idp:AdminCreateUser",
      "cognito-idp:AdminEnableUser",
      "cognito-idp:AdminSetUserPassword",
    ]
    resources = [var.user_pool_arn]
  }
}

resource "aws_iam_role_policy" "cognito" {
  name   = "people"
  role   = aws_iam_role.lambda.id
  policy = data.aws_iam_policy_document.cognito.json
}

resource "aws_cloudwatch_log_group" "this" {
  name              = "/aws/lambda/${local.function_name}"
  retention_in_days = var.log_retention_days
  tags              = var.tags
}

resource "aws_lambda_function" "this" {
  function_name    = local.function_name
  role             = aws_iam_role.lambda.arn
  filename         = data.archive_file.handler.output_path
  source_code_hash = data.archive_file.handler.output_base64sha256
  runtime          = "python3.13"
  handler          = "handler.handler"
  architectures    = ["x86_64"]
  memory_size      = 128
  timeout          = 30

  # No reserved concurrency: a new account's low quota rejects it. Two overlapping runs are safe
  # because each request is idempotent (an existing user is never reset, a repeated recovery sets
  # the same password, and a request already removed is skipped).

  environment {
    variables = {
      USER_POOL_ID             = var.user_pool_id
      APP_ENVIRONMENT          = var.environment
      SECRETS_PARAMETER_PREFIX = var.secrets_parameter_prefix
      REQUEST_TTL_SECONDS      = tostring(var.request_ttl_seconds)
      INVITE_ONLY              = tostring(var.invite_only)
      ALLOWED_GROUPS           = jsonencode(var.groups)
    }
  }

  depends_on = [aws_cloudwatch_log_group.this, aws_iam_role_policy_attachment.logs]
  tags       = var.tags
}

# The Parameter Store change event names the parameter and the operation, never the value.
resource "aws_cloudwatch_event_rule" "request" {
  name        = local.function_name
  description = "A people request written into the app's secret store"
  event_pattern = jsonencode({
    source        = ["aws.ssm"]
    "detail-type" = ["Parameter Store Change"]
    detail = {
      name      = [{ prefix = local.event_name_prefix }]
      operation = ["Create", "Update"]
    }
  })
  tags = var.tags
}

resource "aws_cloudwatch_event_target" "request" {
  rule = aws_cloudwatch_event_rule.request.name
  arn  = aws_lambda_function.this.arn
}

resource "aws_lambda_permission" "events" {
  statement_id  = "AllowEventBridgeInvoke"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.this.function_name
  principal     = "events.amazonaws.com"
  source_arn    = aws_cloudwatch_event_rule.request.arn
}
