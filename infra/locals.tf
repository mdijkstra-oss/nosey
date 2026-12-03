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

  backend_image = "${scaleway_registry_namespace.main.endpoint}/nosey-backend:${var.backend_image_tag}"
  web_image     = "${scaleway_registry_namespace.main.endpoint}/nosey-web:${var.web_image_tag}"

  backend_host = "nosey-api.${var.dns_zone}"
  web_host     = "nosey.${var.dns_zone}"

  # Known before the containers exist, so the extension build and the web
  # container can be configured in the same apply that creates the backend.
  backend_public_url = "https://${local.backend_host}"
  web_public_url     = "https://${local.web_host}"

  # public_endpoint carries a scheme. A CNAME wants a bare host with the
  # trailing dot. The comprehension gives null, not an error, when count is 0.
  backend_endpoint = one([for e in scaleway_container.backend[*].public_endpoint : "${trimprefix(e, "https://")}."])
  web_endpoint     = one([for e in scaleway_container.web[*].public_endpoint : "${trimprefix(e, "https://")}."])

  # Container ids are "<region>/<uuid>". The scw CLI takes the bare uuid.
  backend_container_id = one([for id in scaleway_container.backend[*].id : element(split("/", id), 1)])
  web_container_id     = one([for id in scaleway_container.web[*].id : element(split("/", id), 1)])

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
