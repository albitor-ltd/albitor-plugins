locals {
  # The reserved pool group of the platform's seeded accounts; the auth-cognito API names it too
  # (platformSeededGroup), and var.groups refuses it.
  seeded_group = "platform-seeded"

  # Who administers people: the declared user_admin_groups, else the module's own fallback group.
  # Empty in open mode, where nothing administers people.
  own_user_admin_group = var.sign_up == "invite_only" && length(var.user_admin_groups) == 0
  user_admin_groups = var.sign_up != "invite_only" ? [] : (
    length(var.user_admin_groups) > 0 ? var.user_admin_groups : [var.user_admin_group]
  )

  admin_group = var.admin_group != "" ? var.admin_group : (length(var.groups) > 0 ? var.groups[0] : "")
}

output "user_pool_id" {
  description = "The user pool id."
  value       = aws_cognito_user_pool.this.id
}

output "user_pool_arn" {
  description = "The user pool ARN: the one resource the API's user-administration policy may act on."
  value       = aws_cognito_user_pool.this.arn
}

output "client_id" {
  description = "The public app client id."
  value       = aws_cognito_user_pool_client.this.id
}

output "groups" {
  description = "The group names created in the pool."
  value       = sort(keys(aws_cognito_user_group.this))
}

output "admin_group" {
  description = "The resolved admin group the seed puts the platform's demo and verifier accounts into: services.auth.admin_group, else the first group, else empty (an app with no groups has no roles)."
  value       = local.admin_group
}

output "seeded_group" {
  description = "The reserved group of the platform's seeded accounts, which the auth-cognito API exempts from a signup_domains list. The deploy's seed script adds each fixture account to it."
  value       = aws_cognito_user_group.seeded.name
}

output "user_admin_groups" {
  description = "The groups whose members administer people in an invite_only app, any one enough (the seed puts the owner in each): services.auth.user_admin_groups, else the module's own user-admins group; empty in open mode, where nothing administers people."
  value       = local.user_admin_groups
}

output "invite_only" {
  description = "Whether only an administrator can create accounts (services.auth.sign_up is invite_only)."
  value       = var.sign_up == "invite_only"
}

output "env" {
  description = "The environment the function is handed: AUTH_USER_POOL_ID, AUTH_CLIENT_ID, AUTH_SIGN_UP (invite_only or open: which API actions answer) and AUTH_ADMIN_GROUP (the app's admin role) and AUTH_USER_ADMIN_GROUPS (the groups that may administer people, comma-joined; empty in open) and AUTH_USER_ADMIN_GROUP (the first of them, for an app deployed before the list), AUTH_SIGNUP_DOMAINS (services.auth.signup_domains, comma-joined; empty means no limit), AUTH_POSTURE (private or public) and, with public routes, AUTH_PUBLIC_ROUTES (services.auth.public_routes as written, comma-joined) and AUTH_PUBLIC_BODY_MAX (the byte cap on a public write body), which the auth-cognito plugin reads (Lambda sets AWS_REGION itself)."
  value = merge(
    {
      AUTH_USER_POOL_ID      = aws_cognito_user_pool.this.id
      AUTH_CLIENT_ID         = aws_cognito_user_pool_client.this.id
      AUTH_SIGN_UP           = var.sign_up
      AUTH_ADMIN_GROUP       = local.admin_group
      AUTH_USER_ADMIN_GROUPS = join(",", local.user_admin_groups)
      AUTH_USER_ADMIN_GROUP  = try(local.user_admin_groups[0], "")
      AUTH_SIGNUP_DOMAINS    = join(",", var.signup_domains)
      AUTH_POSTURE           = var.posture
    },
    length(var.public_routes) > 0 ? {
      AUTH_PUBLIC_ROUTES   = join(",", var.public_routes)
      AUTH_PUBLIC_BODY_MAX = "16384"
    } : {}
  )
}
