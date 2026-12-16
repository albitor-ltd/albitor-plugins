# Starting point (deploy-byoa-aws): the stack, written once from the manifest. It is yours from here
# on: change what the stack builds here and in terraform.tfvars, and keep the manifest in step.
#
# The resources live in versioned modules, fetched at the plugin release this file was rendered
# from (?ref=). The stack reads the manifest itself at plan time: nothing here is generated per
# app, so the same file renders every app and a manifest edit is the whole change.

locals {
  manifest_file = coalesce(var.manifest_path, join("/", [path.root, "../..", "albitor.yaml"]))
  manifest      = yamldecode(file(local.manifest_file))

  site   = try(local.manifest.site, null)
  http   = try(local.manifest.http, null)
  tables = try(local.manifest.services.tables, [])
  auth   = try(local.manifest.services.auth, null)

  # The manifest names where the built artefacts are; the pipeline ships exactly these two
  # directories (it builds, then deploys, in separate jobs), so the manifest has to agree.
  static_output = try(local.manifest.build.static.output, "")
  api_output    = try(local.manifest.build.api.output, "")
  # http.handler joins the output directory here and is checked once, by the api module's `binary`
  # variable (a clean relative path, no .. segment), which is where a hostile value stops.
  api_binary = local.http == null ? "" : "${local.api_output}/${try(local.http.handler, "")}"

  # Blocks of albitor.yaml this target does not render. Planning an app that needs one would
  # deploy it without the thing it asked for, so the stack refuses instead.
  unsupported = [
    for k, v in {
      "services.objects" = try(local.manifest.services.objects, [])
      "schedules"        = try(local.manifest.schedules, [])
    } : k if v != null && v != []
  ]

  # Runtime config: a non-secret entry (secret false or absent) becomes a function environment
  # variable; a secret entry (secret: true, no value) adds none, the function reads it from the
  # secret store under secrets_parameter_prefix at call time.
  config_entries = try(local.manifest.config, null) == null ? [] : local.manifest.config
  config_env_list = [
    for e in local.config_entries : {
      key   = try(tostring(e.key), "")
      value = try(tostring(e.value), "")
    } if !try(e.secret, false)
  ]
  config_env_keys = [for e in local.config_env_list : e.key]
  # Names Lambda, the adapter, the platform or the stack's own wiring own. A table's variable is
  # compared by name, so a config entry can never silently replace one.
  config_reserved_prefixes = try(module.api[0].reserved_environment_prefixes, ["AWS_", "AUTH_"])
  config_reserved = [
    for k in local.config_env_keys : k
    if anytrue([for p in local.config_reserved_prefixes : startswith(k, p)]) || k == "PORT" || contains(keys(module.data.table_env), k)
  ]
  config_invalid = [for k in local.config_env_keys : k if !can(regex("^[A-Z][A-Z0-9_]{0,63}$", k))]
  config_duplicate = distinct([
    for i, k in local.config_env_keys : k if contains(slice(local.config_env_keys, 0, i), k)
  ])
  # Grouped by key so a duplicate reaches its own refusal below instead of failing here.
  config_env = { for k, vs in { for e in local.config_env_list : e.key => e.value... } : k => vs[0] }

  name_prefix = "${var.project_name}-${var.environment}"

  # Where the platform wrote the app's secrets, from the segment in the deploy env, which
  # is not the repository name. No segment, no grant: the function then has no secrets to read.
  secrets_parameter_prefix = var.secrets_segment == "" ? "" : "/albitor/apps/${var.secrets_segment}/secrets/"

  # The built shell, read at plan time. A framework build inlines a bootstrap script into its HTML;
  # the site's CSP admits it by hash, never 'unsafe-inline', and the hash comes from the very files
  # about to be shipped, so it cannot go stale. Line endings are normalised first (the HTML parser
  # turns CRLF and CR into LF before a browser hashes a script's text); Terraform's file() and
  # base64sha256() otherwise hash the same UTF-8 bytes the browser does.
  #
  # The apply puts the new policy live before the bundle ships, and a bootstrap names its
  # content-hashed chunks, so its hash changes every build. The shell actually being served (copied
  # out of the site bucket by the deploy workflow, previous_web_build_dir) is hashed the same way
  # and admitted beside the new one. It is what is live, not what an earlier plan expected, so a
  # deploy that applied and then failed to ship cannot leave the next one admitting the wrong pair.
  web_build_dir = coalesce(var.web_build_dir, "${var.build_root}/web/build")
  web_build_dirs = {
    current  = local.web_build_dir
    previous = var.previous_web_build_dir == null ? "" : var.previous_web_build_dir
  }
  web_pages = {
    for k, dir in local.web_build_dirs : k => local.site == null || dir == "" ? {} : {
      for f in fileset(dir, "**/*.html") :
      f => replace(replace(file("${dir}/${f}"), "\r\n", "\n"), "\r", "\n")
    }
  }
  # Inline scripts only: no src, not a JSON or importmap data block, not empty.
  script_hashes = {
    for k, pages in local.web_pages : k => distinct(flatten([
      for f, html in pages : [
        for m in regexall("(?is)<script(\\s[^>]*|)>(.*?)</script>", html) : "'sha256-${base64sha256(m[1])}'"
        if !can(regex("(?i)(^|\\s)src\\s*=", m[0])) &&
        !can(regex("(?i)type\\s*=\\s*[\"']?(application/(ld\\+)?json|importmap)", m[0])) &&
        trimspace(m[1]) != ""
      ]
    ]))
  }
  csp_script_hashes = join(" ", distinct(concat(
    local.script_hashes.current,
    compact(split(" ", trimspace(var.csp_script_hashes))),
  )))
}

# The manifest is not trusted: it is agent-written. Everything it steers is checked here or in the
# module variable it feeds, and a failed check stops the plan.
resource "terraform_data" "manifest" {
  lifecycle {
    # Fail closed, and before anything changes: a site applied without its shell's script hashes
    # would serve a CSP that blocks the bootstrap and blank the live app. An apply that stops here
    # leaves the running site as it was.
    precondition {
      condition     = local.site == null || length(local.web_pages.current) > 0
      error_message = "No built web shell under ${local.web_build_dir} (no *.html found). The site's CSP hashes its inline scripts from the build, so the build must be present when this stack is planned: build the web app and download it to web/build first."
    }
    precondition {
      condition     = try(local.manifest.version, "") == "albitor/v1"
      error_message = "albitor.yaml must declare the manifest version this stack renders."
    }
    precondition {
      condition     = local.site != null || local.http != null
      error_message = "albitor.yaml declares neither site nor http: there is nothing to serve."
    }
    precondition {
      condition     = local.http == null || try(local.http.runtime, "") == "go"
      error_message = "http.runtime must be go: deploy-byoa-aws runs a Go binary behind the Lambda Web Adapter."
    }
    precondition {
      condition     = length(local.unsupported) == 0
      error_message = "albitor.yaml declares ${join(", ", local.unsupported)}, which deploy-byoa-aws does not render yet. It renders site, http, services.tables, services.auth and config. Remove the block, or switch to a deploy target that supports it."
    }
    precondition {
      condition     = length(local.config_invalid) == 0
      error_message = "config keys must match ^[A-Z][A-Z0-9_]{0,63}$; refused: ${join(", ", local.config_invalid)}."
    }
    precondition {
      condition     = length(local.config_reserved) == 0
      error_message = "config declares ${join(", ", local.config_reserved)}, which Lambda, the adapter, the platform or a table own (${join(", ", [for p in local.config_reserved_prefixes : "${p}*"])}, PORT, a table variable). Rename the entry; a secret is a secret: true entry with no value."
    }
    precondition {
      condition     = length(local.config_duplicate) == 0
      error_message = "config declares ${join(", ", local.config_duplicate)} more than once."
    }
    precondition {
      condition     = local.site == null || local.static_output == "web/build"
      error_message = "build.static.output must be web/build, the directory the deploy workflow ships."
    }
    precondition {
      condition     = local.http == null || local.api_output == "api/dist"
      error_message = "build.api.output must be api/dist, the directory the deploy workflow ships."
    }
  }
}

module "data" {
  source = "git::https://github.com/albitor-ltd/albitor-plugins.git//plugins/deploy-byoa-aws/modules/data?ref=deploy-byoa-aws/v0.16.0"

  name_prefix         = local.name_prefix
  tables              = local.tables
  deletion_protection = var.deletion_protection
}

module "auth" {
  source = "git::https://github.com/albitor-ltd/albitor-plugins.git//plugins/deploy-byoa-aws/modules/auth?ref=deploy-byoa-aws/v0.16.0"
  count  = local.auth == null ? 0 : 1

  name_prefix         = local.name_prefix
  app_name            = var.project_name
  sign_in_url         = var.dns_mode != "none" && var.domain_name != "" && var.domain_ready ? "https://${var.domain_name}" : ""
  provider_name       = try(local.auth.provider, "")
  sign_up             = try(local.auth.sign_up, "invite_only")
  signup_domains      = try(local.auth.signup_domains, [])
  posture             = try(local.auth.posture, "private")
  public_routes       = try(local.auth.public_routes, [])
  groups              = try(local.auth.groups, [])
  admin_group         = try(local.auth.admin_group, "")
  user_admin_groups   = try(local.auth.user_admin_groups, [])
  deletion_protection = var.deletion_protection
}

module "api" {
  source = "git::https://github.com/albitor-ltd/albitor-plugins.git//plugins/deploy-byoa-aws/modules/api?ref=deploy-byoa-aws/v0.16.0"
  count  = local.http == null ? 0 : 1

  name_prefix = local.name_prefix
  region      = var.aws_region
  build_root  = var.build_root
  binary      = local.api_binary
  environment = merge(module.data.table_env, try(module.auth[0].env, {}))

  # Non-secret config entries from the manifest. A refused name is held back here so the plan stops at the stack's own check with its message; the module refuses it again.
  config_environment = { for k, v in local.config_env : k => v if !contains(local.config_reserved, k) && !contains(local.config_invalid, k) }
  table_arns         = module.data.table_arns

  # Opt-in, in terraform.tfvars: only when the app's chosen AI provider is Amazon Bedrock.
  bedrock_enabled = var.bedrock_enabled

  secrets_parameter_prefix = local.secrets_parameter_prefix

  # The People screen exists only when sign-up is invite_only; open mode has no administration and
  # so no grant. The module owns the policy, and it is the only sanctioned path to it.
  user_pool_arn      = try(module.auth[0].user_pool_arn, "")
  user_admin_enabled = try(module.auth[0].invite_only, false)
}

# People requests: the platform writes an invitation or an owner recovery into the app's secret store
# (through the role the account owner granted) and this function applies it to the pool. It needs a
# pool and the secrets segment; without either there is nothing to write to or from.
module "user_requests" {
  source = "git::https://github.com/albitor-ltd/albitor-plugins.git//plugins/deploy-byoa-aws/modules/user-requests?ref=deploy-byoa-aws/v0.16.0"
  count  = local.auth != null && local.secrets_parameter_prefix != "" ? 1 : 0

  name_prefix              = local.name_prefix
  region                   = var.aws_region
  environment              = var.environment
  user_pool_id             = module.auth[0].user_pool_id
  user_pool_arn            = module.auth[0].user_pool_arn
  invite_only              = module.auth[0].invite_only
  groups                   = distinct(concat(module.auth[0].groups, module.auth[0].user_admin_groups))
  secrets_parameter_prefix = local.secrets_parameter_prefix
}

module "site" {
  source = "git::https://github.com/albitor-ltd/albitor-plugins.git//plugins/deploy-byoa-aws/modules/site?ref=deploy-byoa-aws/v0.16.0"
  count  = local.site == null ? 0 : 1

  providers = {
    aws           = aws
    aws.us_east_1 = aws.us_east_1
  }

  name_prefix     = local.name_prefix
  api_enabled     = local.http != null
  api_origin_host = local.http == null ? "" : module.api[0].api_host
  spa             = try(local.site.spa, true)
  index_document  = try(local.site.index, "index.html")
  dns_mode        = var.dns_mode
  domain_name     = var.domain_name
  parent_zone_id  = var.parent_zone_id
  domain_ready    = var.domain_ready

  csp_script_hashes          = local.csp_script_hashes
  csp_previous_script_hashes = join(" ", local.script_hashes.previous)
  content_security_policy    = var.content_security_policy
  hsts_include_subdomains    = var.hsts_include_subdomains
  hsts_preload               = var.hsts_preload
}

module "alarms" {
  source = "git::https://github.com/albitor-ltd/albitor-plugins.git//plugins/deploy-byoa-aws/modules/alarms?ref=deploy-byoa-aws/v0.16.0"

  name_prefix   = local.name_prefix
  api_enabled   = local.http != null
  function_name = local.http == null ? "" : module.api[0].function_name
  api_id        = local.http == null ? "" : module.api[0].api_id
  table_names   = module.data.table_names
  alarm_email   = var.alarm_email
}
