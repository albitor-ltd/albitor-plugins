# The managed root stack, planned offline against the real modules (the verify script points the
# git module sources at this checkout) with the AWS provider mocked. Each run reads a manifest
# fixture, so what the stack renders is a function of albitor.yaml alone.
mock_provider "aws" {
  mock_data "aws_iam_policy_document" {
    defaults = {
      json = "{\"Version\":\"2012-10-17\",\"Statement\":[]}"
    }
  }
}

mock_provider "aws" {
  alias = "us_east_1"
}

mock_provider "archive" {}

variables {
  project_name  = "plantrain"
  environment   = "preview"
  dns_mode      = "none"
  manifest_path = "fixtures/full.yaml"
  web_build_dir = "fixtures/web/build"
}

run "a_full_manifest_renders_the_whole_stack" {
  command = plan

  assert {
    condition     = length(module.data.table_names) == 2 && module.data.table_names["data"] == "plantrain-preview-data" && module.data.table_names["orders"] == "plantrain-preview-orders"
    error_message = "one table per services.tables entry, named from the project and environment"
  }
  assert {
    condition     = length(module.api) == 1 && length(module.site) == 1 && length(module.alarms) == 1
    error_message = "site, http and the alarms are all rendered"
  }
  assert {
    condition     = module.api[0].function_name == "plantrain-preview-api"
    error_message = "the function is named from the prefix"
  }
}

run "the_tables_reach_the_function_and_its_role" {
  command = plan

  assert {
    condition     = length(module.data.table_arns) == 2
    error_message = "the role is granted both tables"
  }
  assert {
    condition     = module.data.table_env["ALBITOR_TABLE_DATA"] == "plantrain-preview-data"
    error_message = "the function is handed ALBITOR_TABLE_DATA"
  }
}

run "a_static_manifest_renders_no_api_and_no_alarms_on_one" {
  command = plan
  variables {
    manifest_path = "fixtures/static.yaml"
  }

  assert {
    condition     = length(module.api) == 0 && length(module.site) == 1
    error_message = "no http block, no function and no gateway"
  }
  assert {
    condition     = length(module.data.table_names) == 0
    error_message = "no tables declared, none created"
  }
}

run "an_api_only_manifest_renders_no_site" {
  command = plan
  variables {
    manifest_path = "fixtures/api-only.yaml"
  }

  assert {
    condition     = length(module.api) == 1 && length(module.site) == 0
    error_message = "no site block, no bucket and no distribution"
  }
}

run "a_custom_domain_is_a_choice_made_in_tfvars" {
  command = plan
  variables {
    dns_mode    = "external_delegated"
    domain_name = "app.example.com"
  }

  # The real provider reports the validation record's domain at plan; the mock cannot.
  override_resource {
    target          = module.site[0].aws_acm_certificate.cert[0]
    override_during = plan
    values = {
      domain_validation_options = [{
        domain_name           = "app.example.com"
        resource_record_name  = "_x.app.example.com."
        resource_record_type  = "CNAME"
        resource_record_value = "_y.acm-validations.aws."
      }]
    }
  }

  assert {
    condition     = length(module.site) == 1
    error_message = "the stack plans with a custom domain"
  }
}

run "an_unknown_dns_mode_is_refused" {
  command = plan
  variables {
    dns_mode = "route66"
  }
  expect_failures = [var.dns_mode]
}

run "services_auth_renders_a_user_pool_with_its_groups" {
  command = plan
  variables {
    manifest_path = "fixtures/auth.yaml"
  }

  assert {
    condition     = length(module.auth) == 1 && join(",", module.auth[0].groups) == "admin,reviewer"
    error_message = "services.auth renders one pool with the declared groups"
  }
  assert {
    condition     = !module.auth[0].invite_only
    error_message = "sign_up: open reaches the pool"
  }
  assert {
    condition     = length(module.api) == 1 && length(module.data.table_names) == 1
    error_message = "auth renders beside the API and the tables"
  }
}

run "admin_group_reaches_the_pool_and_the_output" {
  command = plan
  variables {
    manifest_path = "fixtures/auth.yaml"
  }

  assert {
    condition     = module.auth[0].admin_group == "reviewer" && output.auth_admin_group == "reviewer"
    error_message = "a declared services.auth.admin_group is the resolved one"
  }
}

run "auth_groups_lists_every_group_for_the_per_role_seed" {
  command = plan
  variables {
    manifest_path = "fixtures/auth.yaml"
  }

  assert {
    condition     = output.auth_groups == "admin,reviewer"
    error_message = "the seed gets every declared group, sorted"
  }
}

run "auth_groups_is_empty_without_groups" {
  command = plan
  variables {
    manifest_path = "fixtures/auth-minimal.yaml"
  }

  assert {
    condition     = output.auth_groups == ""
    error_message = "no groups, no per-role accounts"
  }
}

run "admin_group_defaults_to_the_first_group" {
  command = plan
  variables {
    manifest_path = "fixtures/auth-default-admin.yaml"
  }

  assert {
    condition     = output.auth_admin_group == "admin"
    error_message = "no admin_group resolves to groups[0]"
  }
}

run "admin_group_is_none_without_groups" {
  command = plan
  variables {
    manifest_path = "fixtures/auth-minimal.yaml"
  }

  assert {
    condition     = output.auth_admin_group == ""
    error_message = "no groups, no admin group"
  }
}

run "sign_up_defaults_to_invite_only_and_posture_does_not_remove_the_pool" {
  command = plan
  variables {
    manifest_path = "fixtures/auth-minimal.yaml"
  }

  assert {
    condition     = length(module.auth) == 1 && length(module.auth[0].groups) == 0
    error_message = "a public-posture app still has a pool"
  }
  assert {
    condition     = module.auth[0].invite_only
    error_message = "sign_up defaults to invite_only"
  }
}

run "invite_only_wires_user_administration_to_the_one_pool" {
  command = plan
  variables {
    manifest_path = "fixtures/auth-minimal.yaml"
  }

  assert {
    condition     = module.api[0].user_admin_policy == "user_admin"
    error_message = "invite_only: the function may administer people in the pool"
  }
  assert {
    condition     = module.auth[0].env.AUTH_SIGN_UP == "invite_only"
    error_message = "the function is told the mode"
  }
}

run "open_sign_up_wires_no_user_administration" {
  command = plan
  variables {
    manifest_path = "fixtures/auth.yaml"
  }

  assert {
    condition     = module.api[0].user_admin_policy == "" && module.auth[0].env.AUTH_SIGN_UP == "open"
    error_message = "open: no People administration, so structurally no Cognito grant"
  }
}

run "signup_domains_reach_the_function_and_default_to_no_limit" {
  command = plan
  variables {
    manifest_path = "fixtures/auth-signup-domains.yaml"
  }

  assert {
    condition     = module.auth[0].env.AUTH_SIGNUP_DOMAINS == "example.org,*.example.co.uk"
    error_message = "services.auth.signup_domains is handed to the function, comma-joined"
  }
}

run "no_signup_domains_means_no_limit" {
  command = plan
  variables {
    manifest_path = "fixtures/auth.yaml"
  }

  assert {
    condition     = module.auth[0].env.AUTH_SIGNUP_DOMAINS == ""
    error_message = "unset means open sign-up, as before"
  }
}

run "public_routes_reach_the_function" {
  command = plan
  variables {
    manifest_path = "fixtures/auth-public.yaml"
  }

  assert {
    condition     = module.auth[0].env.AUTH_POSTURE == "public" && module.auth[0].env.AUTH_PUBLIC_ROUTES == "/listings,/listings/*,GET /api/listings/{id},POST /api/enquiries" && module.auth[0].env.AUTH_PUBLIC_BODY_MAX == "16384"
    error_message = "services.auth.posture and public_routes reach the function as AUTH_POSTURE, AUTH_PUBLIC_ROUTES and AUTH_PUBLIC_BODY_MAX"
  }
}

run "a_private_app_gets_a_private_posture_and_no_routes" {
  command = plan
  variables {
    manifest_path = "fixtures/auth.yaml"
  }

  assert {
    condition     = module.auth[0].env.AUTH_POSTURE == "private" && !contains(keys(module.auth[0].env), "AUTH_PUBLIC_ROUTES")
    error_message = "private is the default and sends no route list"
  }
}

run "no_auth_means_no_user_administration" {
  command = plan
  variables {
    manifest_path = "fixtures/api-only.yaml"
  }

  assert {
    condition     = module.api[0].user_admin_policy == ""
    error_message = "an app with no auth has no pool to administer"
  }
}

run "no_services_auth_renders_no_pool" {
  command = plan
  variables {
    manifest_path = "fixtures/full.yaml"
  }

  assert {
    condition     = length(module.auth) == 0 && output.auth_user_pool_id == ""
    error_message = "no services.auth, no pool"
  }
}

run "a_manifest_that_needs_what_the_target_does_not_render_is_refused_objects" {
  command = plan
  variables {
    manifest_path = "fixtures/unsupported-objects.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "a_manifest_that_needs_what_the_target_does_not_render_is_refused_schedules" {
  command = plan
  variables {
    manifest_path = "fixtures/unsupported-schedules.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "non_secret_config_reaches_the_function_and_secret_entries_do_not" {
  command = plan
  variables {
    manifest_path = "fixtures/config.yaml"
  }

  assert {
    condition = (
      module.api[0].environment_variables["AI_MODEL"] == "anthropic.claude-sonnet-4-5" &&
      module.api[0].environment_variables["AI_MODEL_SUMMARY"] == "amazon.nova-lite-v1:0" &&
      module.api[0].environment_variables["PLAIN_NUMBER"] == "3"
    )
    error_message = "each non-secret config entry is an environment variable of the function"
  }
  assert {
    condition     = module.api[0].environment_variables["EMPTY_FLAG"] == ""
    error_message = "a non-secret entry with no value defaults to the empty string"
  }
  assert {
    condition     = !contains(keys(module.api[0].environment_variables), "OPENAI_API_KEY")
    error_message = "a secret entry adds no environment variable: the function reads it from the secret store"
  }
  assert {
    condition     = module.api[0].environment_variables["ALBITOR_TABLE_DATA"] == "plantrain-preview-data"
    error_message = "the table environment is still handed over beside the config"
  }
}

run "a_secret_entry_may_use_any_name_since_it_adds_no_variable" {
  command = plan
  variables {
    manifest_path = "fixtures/config-secret-reserved.yaml"
  }

  assert {
    condition     = !contains(keys(module.api[0].environment_variables), "ALBITOR_NOTE")
    error_message = "a secret entry never reaches the environment"
  }
}

run "config_naming_an_aws_variable_is_refused" {
  command = plan
  variables {
    manifest_path = "fixtures/config-bad-aws.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "config_naming_the_adapter_port_is_refused" {
  command = plan
  variables {
    manifest_path = "fixtures/config-bad-lwa.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "config_naming_port_is_refused" {
  command = plan
  variables {
    manifest_path = "fixtures/config-bad-port.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "config_naming_a_table_variable_is_refused" {
  command = plan
  variables {
    manifest_path = "fixtures/config-bad-albitor.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "config_naming_an_auth_variable_is_refused" {
  command = plan
  variables {
    manifest_path = "fixtures/config-bad-auth.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "config_with_a_name_the_environment_cannot_hold_is_refused" {
  command = plan
  variables {
    manifest_path = "fixtures/config-bad-lower.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "a_duplicate_config_key_is_refused" {
  command = plan
  variables {
    manifest_path = "fixtures/config-duplicate.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "bedrock_is_off_unless_asked_for" {
  command = plan

  assert {
    condition     = module.api[0].bedrock_policy == ""
    error_message = "no Bedrock grant by default"
  }
}

run "bedrock_enabled_in_tfvars_grants_the_function_role" {
  command = plan
  variables {
    bedrock_enabled = true
  }

  assert {
    condition     = module.api[0].bedrock_policy == "bedrock"
    error_message = "the api module attaches the Bedrock invoke policy"
  }
}

run "another_manifest_version_is_refused" {
  command = plan
  variables {
    manifest_path = "fixtures/bad-version.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "a_runtime_other_than_go_is_refused" {
  command = plan
  variables {
    manifest_path = "fixtures/bad-runtime.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "an_app_with_nothing_to_serve_is_refused" {
  command = plan
  variables {
    manifest_path = "fixtures/nothing-to-serve.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "a_static_output_the_pipeline_does_not_ship_is_refused" {
  command = plan
  variables {
    manifest_path = "fixtures/bad-static-output.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "an_api_output_the_pipeline_does_not_ship_is_refused" {
  command = plan
  variables {
    manifest_path = "fixtures/bad-api-output.yaml"
  }
  expect_failures = [terraform_data.manifest]
}

run "a_project_name_that_is_not_a_plain_name_is_refused" {
  command = plan
  variables {
    project_name = "Plan Train;"
  }
  expect_failures = [var.project_name]
}

run "the_shells_inline_scripts_are_hashed_into_the_csp" {
  command = plan

  assert {
    condition     = output.csp_script_hashes == "'sha256-lfHsu+V7qELRQH2/CegWksFVFi6s8L0K+1qdkyeGoHE='"
    error_message = "one hash: the src script and the JSON block are skipped, and the CRLF copy of the same script hashes as its LF form"
  }
}

# The deploy workflow copies the shell the bucket serves now into previous_web_build_dir before the
# apply: the policy must keep admitting it until the new bundle lands.
run "the_live_shell_is_admitted_beside_the_new_build" {
  command = plan
  variables {
    previous_web_build_dir = "fixtures/web/previous"
  }

  assert {
    condition     = strcontains(module.site[0].content_security_policy, "script-src 'self' 'sha256-lfHsu+V7qELRQH2/CegWksFVFi6s8L0K+1qdkyeGoHE=' 'sha256-U3600DrvYVKlsN4R5WPXjJ5b6vomWiMi5jUzpJa79Wk='; ")
    error_message = "the policy admits the new build's bootstrap and the live one"
  }
  assert {
    condition     = output.csp_script_hashes == "'sha256-lfHsu+V7qELRQH2/CegWksFVFi6s8L0K+1qdkyeGoHE='"
    error_message = "the output is the new build's alone"
  }
}

run "with_nothing_live_the_policy_admits_the_new_build_alone" {
  command = plan

  assert {
    condition     = strcontains(module.site[0].content_security_policy, "script-src 'self' 'sha256-lfHsu+V7qELRQH2/CegWksFVFi6s8L0K+1qdkyeGoHE='; ")
    error_message = "a first deploy admits the new build alone, and reads no HTML from anywhere else"
  }
}

run "a_live_copy_that_is_empty_admits_the_new_build_alone" {
  command = plan
  variables {
    previous_web_build_dir = "fixtures/no-such-build"
  }

  assert {
    condition     = strcontains(module.site[0].content_security_policy, "script-src 'self' 'sha256-lfHsu+V7qELRQH2/CegWksFVFi6s8L0K+1qdkyeGoHE='; ")
    error_message = "an empty bucket copies nothing, and nothing extra is admitted"
  }
}

run "a_site_with_no_built_shell_is_refused_not_served_a_blocking_csp" {
  command = plan
  variables {
    web_build_dir = "fixtures/no-such-build"
  }
  expect_failures = [terraform_data.manifest]
}

run "an_api_only_app_needs_no_web_build" {
  command = plan
  variables {
    manifest_path = "fixtures/api-only.yaml"
    web_build_dir = "fixtures/no-such-build"
  }

  assert {
    condition     = output.csp_script_hashes == ""
    error_message = "no site, no hashes, no build required"
  }
}

run "the_secrets_segment_scopes_the_functions_secret_prefix" {
  command = plan
  variables {
    secrets_segment = "plantrain-app"
  }

  assert {
    condition     = local.secrets_parameter_prefix == "/albitor/apps/plantrain-app/secrets/"
    error_message = "the prefix is the platform's segment, not the project name"
  }
  assert {
    condition     = module.api[0].secrets_parameter_prefix == "/albitor/apps/plantrain-app/secrets/"
    error_message = "the prefix reaches the api module"
  }
}

run "no_secrets_segment_means_no_prefix" {
  command = plan

  assert {
    condition     = local.secrets_parameter_prefix == ""
    error_message = "without a segment the function is granted no secrets"
  }
}

run "people_requests_need_a_pool_and_the_secrets_segment" {
  command = plan
  variables {
    manifest_path   = "fixtures/auth-minimal.yaml"
    secrets_segment = "plantrain-app"
  }

  assert {
    condition     = length(module.user_requests) == 1
    error_message = "an app with a pool and a segment applies the platform's people requests"
  }
  assert {
    condition     = module.user_requests[0].request_parameter_prefix == "/albitor/apps/plantrain-app/secrets/ALBITOR_USER_REQUEST_preview_"
    error_message = "requests are read from the platform's segment, for this environment"
  }
}

run "no_segment_means_no_people_requests" {
  command = plan
  variables {
    manifest_path = "fixtures/auth-minimal.yaml"
  }

  assert {
    condition     = length(module.user_requests) == 0
    error_message = "without a segment the platform has nowhere to write a request"
  }
}

run "no_pool_means_no_people_requests" {
  command = plan
  variables {
    manifest_path   = "fixtures/api-only.yaml"
    secrets_segment = "plantrain-app"
  }

  assert {
    condition     = length(module.user_requests) == 0
    error_message = "an app with no sign-in has nobody to invite"
  }
}

run "user_admin_groups_reach_the_pool_the_output_and_the_user_requests_function" {
  command = plan
  variables {
    manifest_path = "fixtures/auth-user-admin-groups.yaml"
  }

  assert {
    condition     = output.auth_user_admin_groups == "admin,reviewer" && module.auth[0].env.AUTH_USER_ADMIN_GROUPS == "admin,reviewer"
    error_message = "services.auth.user_admin_groups is what the seed and the function are handed"
  }
  assert {
    condition     = length(module.auth[0].user_admin_groups) == 2
    error_message = "no group beyond the declared ones is made"
  }
}

run "no_user_admin_groups_falls_back_to_the_modules_own_group" {
  command = plan
  variables {
    manifest_path = "fixtures/auth-minimal.yaml"
  }

  assert {
    condition     = output.auth_user_admin_groups == "user-admins"
    error_message = "an app that names none keeps the module's own people-admin group"
  }
}
