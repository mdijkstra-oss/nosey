resource "scaleway_rdb_instance" "main" {
  name          = local.name_prefix
  project_id    = scaleway_account_project.nosey.id
  engine        = "PostgreSQL-17"
  node_type     = "db-dev-s"
  is_ha_cluster = false

  # Block storage, because the provider accepts no volume size on lssd. 5 GB
  # is the smallest size Scaleway offers.
  volume_type       = "sbs_5k"
  volume_size_in_gb = 5

  encryption_at_rest = true

  # The API wants a first user, and that user is an admin. Nothing uses it: the
  # backend connects as nosey_owner and nosey_app. Its password is write-only,
  # so it is in no state file. Reset it in the console for break-glass access.
  user_name           = "nosey_admin"
  password_wo         = ephemeral.random_password.database_admin.result
  password_wo_version = 1

  private_network {
    pn_id       = scaleway_vpc_private_network.main.id
    enable_ipam = true
  }

  # No load_balancer block: with a private_network block only, the instance
  # has no public endpoint.
}

resource "scaleway_rdb_database" "main" {
  instance_id = scaleway_rdb_instance.main.id
  name        = "nosey"
}

ephemeral "random_password" "database_admin" {
  length           = 32
  override_special = "-_."
  min_special      = 1
  min_upper        = 1
  min_lower        = 1
  min_numeric      = 1
}

# Scaleway asks for a special character. These three are safe in a URL, and
# the connection strings apply urlencode() anyway.
resource "random_password" "database_owner" {
  length           = 32
  override_special = "-_."
  min_special      = 1
  min_upper        = 1
  min_lower        = 1
  min_numeric      = 1
}

resource "random_password" "database_app" {
  length           = 32
  override_special = "-_."
  min_special      = 1
  min_upper        = 1
  min_lower        = 1
  min_numeric      = 1
}

resource "scaleway_rdb_user" "owner" {
  instance_id = scaleway_rdb_instance.main.id
  name        = "nosey_owner"
  password    = random_password.database_owner.result
  is_admin    = false
}

resource "scaleway_rdb_user" "app" {
  instance_id = scaleway_rdb_instance.main.id
  name        = "nosey_app"
  password    = random_password.database_app.result
  is_admin    = false
}

# Users created after the instance have no rights, and managed PostgreSQL
# refuses GRANT CONNECT. So each user needs a privilege resource. The owner
# creates the tables at the first backend start, so it owns them.
resource "scaleway_rdb_privilege" "owner" {
  instance_id   = scaleway_rdb_instance.main.id
  user_name     = scaleway_rdb_user.owner.name
  database_name = scaleway_rdb_database.main.name
  permission    = "all"
}

# Only the connect right counts here. The table grants come from the backend
# migration, which revokes and grants again at every start.
resource "scaleway_rdb_privilege" "app" {
  instance_id   = scaleway_rdb_instance.main.id
  user_name     = scaleway_rdb_user.app.name
  database_name = scaleway_rdb_database.main.name
  permission    = "readonly"

  # Scaleway applies a privilege only to the objects that exist at that time.
  # Applied again after the migration, readonly would add SELECT on every
  # table, around the migration's grants.
  lifecycle {
    ignore_changes = [permission]
  }
}
