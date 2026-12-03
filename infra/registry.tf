resource "scaleway_registry_namespace" "main" {
  name        = "nosey"
  description = "Images nosey-backend and nosey-web."
  is_public   = false
  project_id  = scaleway_account_project.nosey.id
}
