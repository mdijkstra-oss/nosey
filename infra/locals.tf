locals {
  region = "nl-ams"
  zone   = "nl-ams-1"

  name_prefix = "nosey-prod"

  github_owner       = "mdijkstra-oss"
  github_repository  = "nosey"
  github_environment = "production"

  # CI tags images with the git SHA. A release tag stays possible.
  image_tag_pattern = "^(v[0-9]+\\.[0-9]+\\.[0-9]+|[0-9a-f]{7,40})$"

  backend_enabled = var.backend_image_tag != ""
  web_enabled     = var.web_image_tag != ""
  # The gateway forwards to both, so it needs both.
  gateway_enabled = var.gateway_image_tag != "" && local.backend_enabled && local.web_enabled

  backend_image = "${scaleway_registry_namespace.main.endpoint}/nosey-backend:${var.backend_image_tag}"
  web_image     = "${scaleway_registry_namespace.main.endpoint}/nosey-web:${var.web_image_tag}"
  gateway_image = "${scaleway_registry_namespace.main.endpoint}/nosey-gateway:${var.gateway_image_tag}"

  # Both hosts point to the gateway. The names stay as they were, so the
  # extension and the Webfuse webhook keep their URLs.
  api_host       = "nosey-api.${var.dns_zone}"
  dashboard_host = "nosey.${var.dns_zone}"

  # Known before the gateway exists, so the extension build can be configured
  # in the same apply that creates it.
  backend_public_url = "https://${local.api_host}"
  web_public_url     = "https://${local.dashboard_host}"

  # public_endpoint carries a scheme. A CNAME wants a bare host with the
  # trailing dot. The comprehension gives null, not an error, when count is 0.
  gateway_endpoint = one([for e in scaleway_container.gateway[*].public_endpoint : "${trimprefix(e, "https://")}."])

  # Scaleway documents the private endpoint as http://<container id>.<private
  # network id>.internal. The provider docs do not say if the attribute holds
  # a scheme, so any scheme is removed and http:// is set. HTTPS would need the
  # private endpoint CA in the gateway image.
  backend_private_url = one([for e in scaleway_container.backend[*].private_endpoint : "http://${replace(e, local.url_scheme, "")}"])
  web_private_url     = one([for e in scaleway_container.web[*].private_endpoint : "http://${replace(e, local.url_scheme, "")}"])
  url_scheme          = "/^[a-z]+:\\/\\//"

  # Container ids are "<region>/<uuid>". The scw CLI takes the bare uuid.
  backend_container_id = one([for id in scaleway_container.backend[*].id : element(split("/", id), 1)])
  web_container_id     = one([for id in scaleway_container.web[*].id : element(split("/", id), 1)])
  gateway_container_id = one([for id in scaleway_container.gateway[*].id : element(split("/", id), 1)])

  database_endpoint = scaleway_rdb_instance.main.private_network[0]

  database_url = format(
    "postgres://%s:%s@%s:%d/%s?sslmode=require",
    scaleway_rdb_user.app.name,
    urlencode(random_password.database_app.result),
    local.database_endpoint.ip,
    local.database_endpoint.port,
    scaleway_rdb_database.main.name,
  )

  database_owner_url = format(
    "postgres://%s:%s@%s:%d/%s?sslmode=require",
    scaleway_rdb_user.owner.name,
    urlencode(random_password.database_owner.result),
    local.database_endpoint.ip,
    local.database_endpoint.port,
    scaleway_rdb_database.main.name,
  )

  basic_auth_user = "nosey"
}
