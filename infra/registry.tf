# Namespace names are global across Scaleway (they form the registry URL), so a
# bare "nosey" is likely taken.
resource "scaleway_registry_namespace" "main" {
  name        = "nosey-mdijkstra"
  description = "Images nosey-backend, nosey-web and nosey-gateway."
  is_public   = false
  project_id  = scaleway_account_project.nosey.id
}
