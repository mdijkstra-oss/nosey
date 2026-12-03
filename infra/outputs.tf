output "project_id" {
  value       = scaleway_account_project.nosey.id
  description = "Scaleway project that holds every nosey resource except the state bucket and the DNS zone."
}

output "registry_endpoint" {
  value       = scaleway_registry_namespace.main.endpoint
  description = "Registry namespace for nosey-backend and nosey-web."
}

output "backend_public_url" {
  value       = local.backend_public_url
  description = "Backend URL. Known before the container exists. make webhook and the extension build read it."
}

output "web_public_url" {
  value       = local.web_public_url
  description = "Dashboard URL."
}

output "backend_endpoint" {
  value       = one(scaleway_container.backend[*].public_endpoint)
  description = "Generated endpoint of the backend container. Null until backend_image_tag is set."
}

output "web_endpoint" {
  value       = one(scaleway_container.web[*].public_endpoint)
  description = "Generated endpoint of the web container. Null until web_image_tag is set."
}

output "backend_container_id" {
  value       = local.backend_container_id
  description = "Bare container id, as SCW_BACKEND_CONTAINER_ID. Null until backend_image_tag is set."
}

output "web_container_id" {
  value       = local.web_container_id
  description = "Bare container id, as SCW_WEB_CONTAINER_ID. Null until web_image_tag is set."
}

output "database_private_endpoint" {
  value       = "${local.database_endpoint.ip}:${local.database_endpoint.port}"
  description = "Database address on the private network. There is no public endpoint."
}

output "basic_auth_user" {
  value       = local.basic_auth_user
  description = "Dashboard user."
}

output "basic_auth_password" {
  value       = random_password.basic_auth.result
  sensitive   = true
  description = "Dashboard password. Read it with make get KEY=basic_auth_password."
}
