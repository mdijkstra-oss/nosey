resource "scaleway_container_namespace" "main" {
  name        = local.name_prefix
  description = "nosey backend and web dashboard."
  project_id  = scaleway_account_project.nosey.id
}

# PORT is not set in environment_variables: Scaleway reserves the name and
# injects it from `port`.

resource "scaleway_container" "backend" {
  count = local.backend_enabled ? 1 : 0

  name         = "${local.name_prefix}-backend"
  namespace_id = scaleway_container_namespace.main.id

  image = local.backend_image
  port  = 8080

  # Scale to zero would drop the LISTEN connection that feeds the live stream.
  min_scale = 1
  max_scale = 2

  memory_limit_bytes = 256 * 1000 * 1000
  cpu_limit          = 140

  # Webfuse and the extension call it directly. Dashboard routes check basic
  # auth in the backend itself.
  privacy                = "public"
  https_connections_only = true

  private_network_id = scaleway_vpc_private_network.main.id

  environment_variables = {
    BACKEND_CORS_ORIGIN     = var.backend_cors_origin
    BACKEND_SENSITIVE_PATHS = var.backend_sensitive_paths
  }

  secret_environment_variables = {
    DATABASE_URL                = local.database_url
    DATABASE_OWNER_URL          = local.database_owner_url
    WEBFUSE_WEBHOOK_SECRET      = var.webfuse_webhook_secret
    BACKEND_BASIC_AUTH_USER     = local.basic_auth_user
    BACKEND_BASIC_AUTH_PASSWORD = random_password.basic_auth.result
  }

  liveness_probe {
    http {
      path = "/healthz"
    }

    failure_threshold = 3
    interval          = "10s"
    timeout           = "5s"
  }

  # The tag variable sets the first image only. After that, CI deploys.
  lifecycle {
    ignore_changes = [image]
  }

  depends_on = [
    scaleway_rdb_privilege.owner,
    scaleway_rdb_privilege.app,
  ]
}

resource "scaleway_container" "web" {
  count = local.web_enabled ? 1 : 0

  name         = "${local.name_prefix}-web"
  namespace_id = scaleway_container_namespace.main.id

  image = local.web_image
  port  = 8080

  min_scale = 1
  max_scale = 2

  memory_limit_bytes = 128 * 1000 * 1000
  cpu_limit          = 70

  privacy                = "public"
  https_connections_only = true

  # The default timeout (300 s) also cuts SSE streams. Caddy sits in the same
  # request path as the backend, so this timeout must not be lower than the
  # backend's. Both keep the default.

  environment_variables = {
    BACKEND_PUBLIC_URL = local.backend_public_url
  }

  liveness_probe {
    http {
      path = "/healthz"
    }

    failure_threshold = 3
    interval          = "10s"
    timeout           = "5s"
  }

  lifecycle {
    ignore_changes = [image]
  }
}

resource "random_password" "basic_auth" {
  length  = 32
  special = false
}
