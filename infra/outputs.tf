output "project_id" {
  value       = scaleway_account_project.nosey.id
  description = "Scaleway project that holds every nosey resource except the state bucket and the DNS zone."
}

output "registry_endpoint" {
  value       = scaleway_registry_namespace.main.endpoint
  description = "Registry namespace for nosey-backend, nosey-web and nosey-gateway."
}

output "backend_public_url" {
  value       = local.backend_public_url
  description = "Public URL of the ingest and webhook routes, on the gateway. Known before the gateway exists. make webhook and the extension build read it."
}

output "web_public_url" {
  value       = local.web_public_url
  description = "Dashboard URL, on the gateway."
}

output "gateway_endpoint" {
  value       = one(scaleway_container.gateway[*].public_endpoint)
  description = "Generated endpoint of the gateway container, the target of both CNAME records. Null until the gateway exists."
}

output "backend_private_url" {
  value       = local.backend_private_url
  description = "Backend private endpoint. Only the private network reaches it. Null until backend_image_tag is set."
}

output "web_private_url" {
  value       = local.web_private_url
  description = "Web private endpoint. Only the private network reaches it. Null until web_image_tag is set."
}

output "backend_container_id" {
  value       = local.backend_container_id
  description = "Bare container id, as SCW_BACKEND_CONTAINER_ID. Null until backend_image_tag is set."
}

output "web_container_id" {
  value       = local.web_container_id
  description = "Bare container id, as SCW_WEB_CONTAINER_ID. Null until web_image_tag is set."
}

output "gateway_container_id" {
  value       = local.gateway_container_id
  description = "Bare container id, as SCW_GATEWAY_CONTAINER_ID. Null until the gateway exists."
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
  description = "Dashboard password. The gateway holds only its bcrypt hash. Read it with make get KEY=basic_auth_password."
}
