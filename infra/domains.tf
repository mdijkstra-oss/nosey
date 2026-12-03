# A container domain makes Scaleway issue and renew the certificate. Its
# HTTP-01 check needs the CNAME in public DNS first, so each binding waits on
# its own record.

resource "scaleway_container_domain" "backend" {
  count = local.backend_enabled ? 1 : 0

  container_id = scaleway_container.backend[0].id
  hostname     = local.backend_host

  depends_on = [scaleway_domain_record.backend]
}

resource "scaleway_container_domain" "web" {
  count = local.web_enabled ? 1 : 0

  container_id = scaleway_container.web[0].id
  hostname     = local.web_host

  depends_on = [scaleway_domain_record.web]
}
