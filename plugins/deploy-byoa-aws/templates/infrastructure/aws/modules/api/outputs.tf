output "function_name" {
  description = "The API function's name."
  value       = aws_lambda_function.api.function_name
}

output "api_id" {
  description = "The HTTP API's id."
  value       = aws_apigatewayv2_api.api.id
}

output "api_endpoint" {
  description = "The API Gateway endpoint (CloudFront fronts it at /api/*)."
  value       = aws_apigatewayv2_api.api.api_endpoint
}

output "api_host" {
  description = "The API Gateway host name, the CloudFront origin for /api/*."
  value       = "${aws_apigatewayv2_api.api.id}.execute-api.${var.region}.amazonaws.com"
}

output "role_name" {
  description = "The function's execution role name."
  value       = aws_iam_role.lambda.name
}

output "role_arn" {
  description = "The function's execution role ARN."
  value       = aws_iam_role.lambda.arn
}

output "user_admin_policy" {
  description = "The name of the user-administration policy on the function's role, or empty when sign-up is not invite_only and there is none."
  value       = try(aws_iam_role_policy.user_admin[0].name, "")
}

output "secrets_parameter_prefix" {
  description = "The SSM path prefix the function may read its secrets under; empty when it has no grant."
  value       = var.secrets_parameter_prefix
}

output "bedrock_policy" {
  description = "The name of the Amazon Bedrock invoke policy on the function's role, or empty when bedrock_enabled is false and there is none."
  value       = try(aws_iam_role_policy.bedrock[0].name, "")
}

output "environment_variables" {
  description = "The function's environment: the config entries, tables and auth variables, and the adapter's. Holds no secret: those are read from the secret store."
  value       = aws_lambda_function.api.environment[0].variables
}

output "reserved_environment_prefixes" {
  description = "Environment variable name prefixes a manifest config entry may not use (PORT is refused too)."
  value       = local.reserved_environment_prefixes
}
