output "function_name" {
  description = "The function that applies people requests."
  value       = aws_lambda_function.this.function_name
}

output "request_parameter_prefix" {
  description = "The name prefix the platform writes this environment's requests under; the rest of the name is a 32-character id."
  value       = local.request_name
}
