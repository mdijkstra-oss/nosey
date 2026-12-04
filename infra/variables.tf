variable "organization_id" {
  type        = string
  description = "Scaleway organization that owns the nosey project."

  validation {
    condition     = can(regex("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$", var.organization_id))
    error_message = "organization_id must be a lower-case UUID."
  }
}

variable "api_key_expires_at" {
  type        = string
  description = "RFC3339 expiry of the nosey-ci API key. The organization requires an expiry on every key. Rotate before it lapses."

  validation {
    condition     = can(formatdate("YYYY", var.api_key_expires_at))
    error_message = "api_key_expires_at must be an RFC3339 timestamp, for example 2026-12-18T00:00:00Z."
  }
}

# Every variable below has a default, also where the value is required in
# practice. A variable with no default never reaches its own validation block:
# tofu asks for it, or fails with "No value for required variable". The
# Makefile passes -input=false, so a missing value is an error, not a prompt.

variable "dns_zone" {
  type        = string
  default     = "mdijkstra.dev"
  description = "Existing Scaleway DNS zone that receives the nosey and nosey-api records."

  # scaleway_domain_record creates a zone when dns_zone names one that does
  # not exist, so a typo gives a new, useless zone and no error.
  validation {
    condition     = can(regex("^[a-z0-9-]+\\.[a-z]{2,}$", var.dns_zone))
    error_message = "dns_zone must be a bare registrable domain such as example.dev: not a subdomain and not a URL."
  }
}

variable "backend_image_tag" {
  type        = string
  default     = ""
  description = "Tag of nosey-backend in the registry that the backend container starts with. Empty creates no container. After the first apply, CI owns the image."

  validation {
    condition     = var.backend_image_tag == "" || can(regex(local.image_tag_pattern, var.backend_image_tag))
    error_message = "backend_image_tag must be empty, a release tag such as v1.2.3, or a git SHA of 7 to 40 lower-case hex characters."
  }
}

variable "web_image_tag" {
  type        = string
  default     = ""
  description = "Tag of nosey-web in the registry that the web container starts with. Empty creates no container. After the first apply, CI owns the image."

  validation {
    condition     = var.web_image_tag == "" || can(regex(local.image_tag_pattern, var.web_image_tag))
    error_message = "web_image_tag must be empty, a release tag such as v1.2.3, or a git SHA of 7 to 40 lower-case hex characters."
  }
}

variable "gateway_image_tag" {
  type        = string
  default     = ""
  description = "Tag of nosey-gateway in the registry that the gateway container starts with. The gateway also needs backend_image_tag and web_image_tag. Empty creates no gateway, no DNS record and no domain. After the first apply, CI owns the image."

  validation {
    condition     = var.gateway_image_tag == "" || can(regex(local.image_tag_pattern, var.gateway_image_tag))
    error_message = "gateway_image_tag must be empty, a release tag such as v1.2.3, or a git SHA of 7 to 40 lower-case hex characters."
  }
}

variable "webfuse_api_base" {
  type        = string
  default     = "https://surfly.online"
  description = "Webfuse REST API host of the Space. A Space key gives 401 on any other host."

  validation {
    condition     = can(regex("^https://[a-z0-9.-]+$", var.webfuse_api_base))
    error_message = "webfuse_api_base must be an https origin with no path and no trailing slash."
  }
}

variable "webfuse_space_id" {
  type        = string
  default     = ""
  description = "Numeric id of the Webfuse Space that runs the extension."

  validation {
    condition     = can(regex("^[0-9]+$", var.webfuse_space_id))
    error_message = "webfuse_space_id must be the numeric Space id from Webfuse Studio."
  }
}

variable "webfuse_extension_id" {
  type        = string
  default     = ""
  description = "Webfuse extension id. Empty until the first extension deploy creates the extension and prints its id."

  validation {
    condition     = var.webfuse_extension_id == "" || can(regex("^[0-9A-Za-z_-]+$", var.webfuse_extension_id))
    error_message = "webfuse_extension_id must be empty or the id that the extension deploy printed."
  }
}

variable "webfuse_space_key" {
  type        = string
  sensitive   = true
  default     = ""
  description = "Webfuse Space REST key (rk_...). Goes to the GitHub Environment as the secret WEBFUSE_SPACE_KEY."

  validation {
    condition     = startswith(var.webfuse_space_key, "rk_") && var.webfuse_space_key == trimspace(var.webfuse_space_key)
    error_message = "webfuse_space_key must be a Space REST key that starts with rk_ and has no surrounding whitespace. Set TF_VAR_webfuse_space_key in infra/.env."
  }
}

variable "webfuse_webhook_secret" {
  type        = string
  sensitive   = true
  default     = ""
  description = "Webfuse webhook signing secret. Goes to the backend container as WEBFUSE_WEBHOOK_SECRET."

  # A trailing newline is a different HMAC key, and the mismatch shows only as
  # a 401 on the first real delivery.
  validation {
    condition     = var.webfuse_webhook_secret != "" && var.webfuse_webhook_secret == trimspace(var.webfuse_webhook_secret)
    error_message = "webfuse_webhook_secret must be set and have no surrounding whitespace. Set TF_VAR_webfuse_webhook_secret in infra/.env."
  }
}

variable "backend_cors_origin" {
  type        = string
  default     = "*"
  description = "Access-Control-Allow-Origin of the ingest routes. Starts as *, then becomes the extension origin that the backend logs."

  validation {
    condition     = var.backend_cors_origin == "*" || can(regex("^https://[a-z0-9.-]+(:[0-9]+)?$", var.backend_cors_origin))
    error_message = "backend_cors_origin must be * or one https origin with no path, for example https://extensions.example.com."
  }
}

variable "backend_sensitive_paths" {
  type        = string
  default     = "/checkout,/billing,/settings"
  description = "Comma-separated path prefixes that the backend marks as sensitive."

  validation {
    condition     = can(regex("^/[^,\\s]*(,/[^,\\s]*)*$", var.backend_sensitive_paths))
    error_message = "backend_sensitive_paths must be comma-separated paths that each start with /, with no spaces."
  }
}

variable "state_passphrase" {
  type        = string
  sensitive   = true
  default     = ""
  description = "Passphrase of the state encryption key. Set TF_VAR_state_passphrase in infra/.env and keep a copy in a password manager."

  # The pbkdf2 key provider refuses a passphrase under 16 characters.
  validation {
    condition     = length(var.state_passphrase) >= 16
    error_message = "state_passphrase must have at least 16 characters."
  }
}
