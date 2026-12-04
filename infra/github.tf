# GitHub Environments on a private repository need a paid plan. The repository
# becomes public before the first apply (INFRA.md, First deploy order).

resource "github_repository_environment" "production" {
  repository  = local.github_repository
  environment = local.github_environment

  deployment_branch_policy {
    protected_branches     = false
    custom_branch_policies = true
  }
}

resource "github_repository_environment_deployment_policy" "main" {
  repository     = local.github_repository
  environment    = github_repository_environment.production.environment
  branch_pattern = "main"
}

locals {
  # GitHub refuses an empty variable value. A value that is not there yet is
  # left out, and the deploy scripts read an unset name as empty.
  ci_variables = merge(
    {
      SCW_DEFAULT_PROJECT_ID      = scaleway_account_project.nosey.id
      SCW_DEFAULT_ORGANIZATION_ID = var.organization_id
      SCW_DEFAULT_REGION          = local.region
      SCW_REGISTRY_ENDPOINT       = scaleway_registry_namespace.main.endpoint
      BACKEND_PUBLIC_URL          = local.backend_public_url
      WEBFUSE_API_BASE            = var.webfuse_api_base
      WEBFUSE_SPACE_ID            = var.webfuse_space_id
    },
    local.backend_enabled ? { SCW_BACKEND_CONTAINER_ID = local.backend_container_id } : {},
    local.web_enabled ? { SCW_WEB_CONTAINER_ID = local.web_container_id } : {},
    local.gateway_enabled ? { SCW_GATEWAY_CONTAINER_ID = local.gateway_container_id } : {},
    var.webfuse_extension_id != "" ? { WEBFUSE_EXTENSION_ID = var.webfuse_extension_id } : {},
  )

  ci_secrets = {
    SCW_ACCESS_KEY    = scaleway_iam_api_key.ci.access_key
    SCW_SECRET_KEY    = scaleway_iam_api_key.ci.secret_key
    WEBFUSE_SPACE_KEY = var.webfuse_space_key
  }
}

resource "github_actions_environment_variable" "ci" {
  for_each = local.ci_variables

  repository    = local.github_repository
  environment   = github_repository_environment.production.environment
  variable_name = each.key
  value         = each.value
}

# for_each takes the names only: a map with sensitive values is refused.
resource "github_actions_environment_secret" "ci" {
  for_each = toset(keys(local.ci_secrets))

  repository      = local.github_repository
  environment     = github_repository_environment.production.environment
  secret_name     = each.key
  plaintext_value = local.ci_secrets[each.key]
}
