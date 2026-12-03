resource "scaleway_vpc" "main" {
  name       = local.name_prefix
  project_id = scaleway_account_project.nosey.id
}

# Holds the backend container and the database. The database has no public
# endpoint, so this network is its only way in.
resource "scaleway_vpc_private_network" "main" {
  name       = local.name_prefix
  vpc_id     = scaleway_vpc.main.id
  project_id = scaleway_account_project.nosey.id
}
