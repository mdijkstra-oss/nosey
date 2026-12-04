resource "scaleway_vpc" "main" {
  name       = local.name_prefix
  project_id = scaleway_account_project.nosey.id
}

# Holds the three containers and the database. The database, the backend and
# the web container have no public endpoint, so this network is their only way
# in. The gateway reaches backend and web here.
resource "scaleway_vpc_private_network" "main" {
  name       = local.name_prefix
  vpc_id     = scaleway_vpc.main.id
  project_id = scaleway_account_project.nosey.id
}
