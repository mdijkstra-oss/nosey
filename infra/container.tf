resource "scaleway_container_namespace" "main" {
  name        = local.name_prefix
  description = "nosey gateway, backend and web dashboard."
  project_id  = scaleway_account_project.nosey.id
}

# PORT is not set in environment_variables: Scaleway reserves the name and
# injects it from `port`.
#
# The gateway is the only public entry. Backend and web have no public
# endpoint and no domain, so only the private network reaches them. A custom
# domain works with the public endpoint off, so no domain may stay on them
# (Scaleway docs, serverless-containers/network-and-security/use-private-networks).
#
# The default timeout (300 s) also cuts SSE streams. The gateway sits in the
# same request path as the backend, so its timeout must not be lower than the
# backend's. All three keep the default.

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

  # "public" means no IAM token. The public endpoint is off, so only the
  # private network reaches the container.
  privacy                        = "public"
  enable_default_public_endpoint = false
  enable_private_endpoint        = true
  private_network_id             = scaleway_vpc_private_network.main.id

  environment_variables = {
    BACKEND_CORS_ORIGIN     = var.backend_cors_origin
    BACKEND_SENSITIVE_PATHS = var.backend_sensitive_paths
  }

  secret_environment_variables = {
    DATABASE_URL           = local.database_url
    DATABASE_OWNER_URL     = local.database_owner_url
    WEBFUSE_WEBHOOK_SECRET = var.webfuse_webhook_secret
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

  privacy                        = "public"
  enable_default_public_endpoint = false
  enable_private_endpoint        = true
  private_network_id             = scaleway_vpc_private_network.main.id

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

resource "scaleway_container" "gateway" {
  count = local.gateway_enabled ? 1 : 0

  name         = "${local.name_prefix}-gateway"
  namespace_id = scaleway_container_namespace.main.id

  image = local.gateway_image
  port  = 8080

  min_scale = 1
  max_scale = 2

  # bcrypt runs once per new login and instance. Caddy caches a match.
  memory_limit_bytes = 128 * 1000 * 1000
  cpu_limit          = 140

  # Webfuse and the extension call it. It asks for the dashboard login itself.
  privacy                = "public"
  https_connections_only = true

  # Only for the way out to the private endpoints. No private endpoint of its own.
  private_network_id = scaleway_vpc_private_network.main.id

  environment_variables = {
    BACKEND_PRIVATE_URL     = local.backend_private_url
    WEB_PRIVATE_URL         = local.web_private_url
    GATEWAY_BASIC_AUTH_USER = local.basic_auth_user
  }

  secret_environment_variables = {
    GATEWAY_BASIC_AUTH_HASH = random_password.basic_auth.bcrypt_hash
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
