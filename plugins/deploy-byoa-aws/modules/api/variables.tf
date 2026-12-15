variable "name_prefix" {
  description = "Prefix for every AWS name the module derives, such as plantrain-preview."
  type        = string

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{1,40}$", var.name_prefix))
    error_message = "name_prefix must be 2 to 41 lower-case letters, digits and hyphens, starting with a letter."
  }
}

variable "region" {
  description = "The AWS region the function runs in; it selects the Lambda Web Adapter layer."
  type        = string

  validation {
    condition     = can(regex("^[a-z]{2}(-[a-z]+)+-[0-9]$", var.region))
    error_message = "region must look like eu-west-2."
  }
}

variable "build_root" {
  description = "Directory the built artefacts sit under, relative to the root module. Set by the pipeline, never by the manifest."
  type        = string
  default     = "../.."

  validation {
    condition     = can(regex("^[A-Za-z0-9_./-]+$", var.build_root))
    error_message = "build_root may hold letters, digits and _ . / - only."
  }
}

variable "binary" {
  description = "The built Go binary, relative to build_root: build.api.output joined to http.handler. It comes from the manifest, which is not trusted."
  type        = string

  validation {
    condition = (
      can(regex("^[A-Za-z0-9_][A-Za-z0-9_./-]*$", var.binary)) &&
      !contains(split("/", var.binary), "..") &&
      !contains(split("/", var.binary), ".") &&
      !contains(split("/", var.binary), "") &&
      length(var.binary) <= 200
    )
    error_message = "binary must be a clean relative path of letters, digits and _ . / - with no .. or . segment."
  }
}

variable "environment" {
  description = "Environment variables for the function. AWS_* and PORT belong to Lambda and the adapter and are refused."
  type        = map(string)
  default     = {}

  validation {
    condition = alltrue([
      for k, v in var.environment : can(regex("^[A-Z][A-Z0-9_]{0,63}$", k)) && !startswith(k, "AWS_") && k != "PORT"
    ])
    error_message = "Environment names must match ^[A-Z][A-Z0-9_]{0,63}$ and must not start AWS_ or be PORT: Lambda and the adapter set those."
  }
}

variable "config_environment" {
  description = "Non-secret config entries from the manifest, set as environment variables of the function. Names Lambda, the adapter, the platform or auth own are refused, and so is a name the environment variable already sets."
  type        = map(string)
  default     = {}

  validation {
    condition = alltrue([
      for k, v in var.config_environment :
      can(regex("^[A-Z][A-Z0-9_]{0,63}$", k)) && k != "PORT" && !startswith(k, "AWS_") && !startswith(k, "ALBITOR_TABLE_") && !startswith(k, "ALBITOR_QUEUE_") && !startswith(k, "ALBITOR_LOCAL") && !startswith(k, "ALBITOR_SECRETS_PARAMETER_PREFIX") && !startswith(k, "AUTH_")
    ])
    error_message = "config names must match ^[A-Z][A-Z0-9_]{0,63}$ and must not be PORT or start with a reserved prefix."
  }
}

variable "table_arns" {
  description = "ARNs of the tables the function may use."
  type        = list(string)
  default     = []

  validation {
    condition     = alltrue([for a in var.table_arns : can(regex("^arn:aws:dynamodb:[a-z0-9-]+:[0-9]{12}:table/[A-Za-z0-9_.-]+$", a))])
    error_message = "Each table ARN must be a DynamoDB table ARN."
  }
}

variable "secrets_parameter_prefix" {
  description = "SSM path prefix the function may read its secrets under, such as /albitor/apps/plantrain/secrets/. Empty grants nothing and sets no environment variable."
  type        = string
  default     = ""

  validation {
    condition     = var.secrets_parameter_prefix == "" || can(regex("^/[A-Za-z0-9._/-]{1,200}/$", var.secrets_parameter_prefix))
    error_message = "secrets_parameter_prefix must be empty or an SSM path starting and ending with /."
  }
}

variable "secrets_kms_key_arn" {
  description = "ARN of the customer-managed KMS key the secrets are sealed with. Null (the AWS-managed alias/aws/ssm key, which the platform uses) grants no kms:Decrypt."
  type        = string
  default     = null

  validation {
    condition     = var.secrets_kms_key_arn == null || can(regex("^arn:aws:kms:[a-z0-9-]+:[0-9]{12}:key/[A-Za-z0-9-]+$", var.secrets_kms_key_arn))
    error_message = "secrets_kms_key_arn must be a KMS key ARN."
  }
}

variable "user_pool_arn" {
  description = "ARN of the Cognito user pool the function administers people in (invite_only). Empty when the app has no auth."
  type        = string
  default     = ""

  validation {
    condition     = var.user_pool_arn == "" || can(regex("^arn:aws:cognito-idp:[a-z0-9-]+:[0-9]{12}:userpool/[A-Za-z0-9_-]+$", var.user_pool_arn))
    error_message = "user_pool_arn must be empty or a Cognito user pool ARN."
  }
}

variable "user_admin_enabled" {
  description = "Grant the function the Cognito calls the People screen needs, on user_pool_arn alone. True only when sign-up is invite_only; in open mode nothing administers people and no grant exists."
  type        = bool
  default     = false

  validation {
    condition     = !var.user_admin_enabled || var.user_pool_arn != ""
    error_message = "user_admin_enabled needs user_pool_arn: the grant names exactly one pool."
  }
}

variable "bedrock_enabled" {
  description = "Grant the function role the four Amazon Bedrock invoke calls on foundation models and inference profiles in this account. True only when the app's AI provider is Amazon Bedrock."
  type        = bool
  default     = false
}

variable "lambda_adapter_layer_arn" {
  description = "ARN of the AWS Lambda Web Adapter layer. Null derives the pinned x86_64 layer for the region."
  type        = string
  default     = null

  validation {
    condition     = var.lambda_adapter_layer_arn == null || can(regex("^arn:aws:lambda:[a-z0-9-]+:[0-9]{12}:layer:[A-Za-z0-9_-]+:[0-9]+$", var.lambda_adapter_layer_arn))
    error_message = "lambda_adapter_layer_arn must be a Lambda layer version ARN."
  }
}

variable "lambda_memory_mb" {
  description = "Lambda memory size in MB."
  type        = number
  default     = 256

  validation {
    condition     = var.lambda_memory_mb >= 128 && var.lambda_memory_mb <= 3008
    error_message = "lambda_memory_mb must be between 128 and 3008."
  }
}

variable "lambda_timeout_s" {
  description = "Lambda timeout in seconds. API Gateway ends a request at 30 seconds, so a longer timeout buys nothing."
  type        = number
  default     = 15

  validation {
    condition     = var.lambda_timeout_s >= 1 && var.lambda_timeout_s <= 30
    error_message = "lambda_timeout_s must be between 1 and 30."
  }
}

variable "throttle_rate" {
  description = "Steady requests per second the stage allows."
  type        = number
  default     = 50
}

variable "throttle_burst" {
  description = "Burst requests the stage allows."
  type        = number
  default     = 100
}

variable "log_retention_days" {
  description = "Days the function's logs are kept."
  type        = number
  default     = 14
}

variable "tags" {
  description = "Tags for every resource."
  type        = map(string)
  default     = {}
}
