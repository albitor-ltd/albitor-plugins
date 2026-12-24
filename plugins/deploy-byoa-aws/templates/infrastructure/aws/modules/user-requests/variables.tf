variable "name_prefix" {
  description = "Prefix for every AWS name the module derives, such as my-app-preview."
  type        = string

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{1,40}$", var.name_prefix))
    error_message = "name_prefix must be 2 to 41 lower-case letters, digits and hyphens, starting with a letter."
  }
}

variable "region" {
  description = "The AWS region the function runs in."
  type        = string

  validation {
    condition     = can(regex("^[a-z]{2}(-[a-z]+)+-[0-9]$", var.region))
    error_message = "region must look like eu-west-2."
  }
}

variable "environment" {
  description = "The deployment environment (preview, live, ...). The platform names it in each request's parameter, so only this stack's requests start the function."
  type        = string

  validation {
    condition     = can(regex("^[a-z][a-z0-9]{1,8}$", var.environment))
    error_message = "environment must be 2 to 9 lower-case letters and digits, starting with a letter."
  }
}

variable "user_pool_id" {
  description = "The app's user pool id."
  type        = string
}

variable "user_pool_arn" {
  description = "The app's user pool ARN: the one resource the function's Cognito calls may act on."
  type        = string

  validation {
    condition     = can(regex("^arn:aws:cognito-idp:[a-z0-9-]+:[0-9]{12}:userpool/[A-Za-z0-9_.-]+$", var.user_pool_arn))
    error_message = "user_pool_arn must be a Cognito user pool ARN."
  }
}

variable "invite_only" {
  description = "Whether services.auth.sign_up is invite_only: then an invitation carries a temporary password and the pool sends no email. Owner recovery works in both modes."
  type        = bool
}

variable "groups" {
  description = "The groups an invitation may add a person to: the app's declared groups and the people-admin group. The platform's reserved seeded group is refused regardless."
  type        = list(string)
  default     = []

  validation {
    condition     = alltrue([for g in var.groups : can(regex("^[a-z][a-z0-9-]{1,31}$", g))])
    error_message = "Each group name must match ^[a-z][a-z0-9-]{1,31}$."
  }
}

variable "secrets_parameter_prefix" {
  description = "The app's secret-store prefix, /albitor/apps/<segment>/secrets/, which the platform writes requests under."
  type        = string

  validation {
    condition     = can(regex("^/albitor/apps/[A-Za-z0-9._-]{1,100}/secrets/$", var.secrets_parameter_prefix))
    error_message = "secrets_parameter_prefix must be /albitor/apps/<segment>/secrets/."
  }
}

variable "request_ttl_seconds" {
  description = "How old a request may be, by its parameter's own modification time, before it is refused."
  type        = number
  default     = 900

  validation {
    condition     = var.request_ttl_seconds >= 60 && var.request_ttl_seconds <= 3600
    error_message = "request_ttl_seconds must be between 60 and 3600."
  }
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
