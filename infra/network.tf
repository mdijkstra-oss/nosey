resource "scaleway_vpc" "main" {
  name       = local.name_prefix
  project_id = scaleway_account_project.nosey.id
}

# Holds the two containers and the database. The database and the backend have
# no public endpoint, so this network is their only way in. The gateway reaches
# the backend here.
resource "scaleway_vpc_private_network" "main" {
  name       = local.name_prefix
  vpc_id     = scaleway_vpc.main.id
  project_id = scaleway_account_project.nosey.id
}
