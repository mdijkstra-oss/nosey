terraform {
  # use_lockfile on the S3 backend needs 1.10. Ephemeral resources and
  # write-only arguments (the database admin password) need 1.11.
  required_version = ">= 1.11"

  required_providers {
    scaleway = {
      source  = "scaleway/scaleway"
      version = "~> 2.94"
    }

    random = {
      source  = "hashicorp/random"
      version = "~> 3.9"
    }

    github = {
      source  = "integrations/github"
      version = "~> 6.13"
    }
  }

  # The bucket lives in the main project, not in nosey: an API key reaches
  # Object Storage in its default project only, and the local scw key defaults
  # to the main project.
  backend "s3" {
    bucket = "nosey-tfstate"
    key    = "nosey/terraform.tfstate"
    region = "nl-ams"

    endpoints = {
      s3 = "https://s3.nl-ams.scw.cloud"
    }

    skip_credentials_validation = true
    skip_region_validation      = true
    skip_requesting_account_id  = true
    skip_metadata_api_check     = true
    skip_s3_checksum            = true

    use_lockfile = true
  }

  # The state holds the database passwords and the CI key, so it is encrypted
  # before it leaves this machine. The passphrase reaches this block through
  # early variable evaluation. A lost passphrase is a lost state.
  encryption {
    key_provider "pbkdf2" "passphrase" {
      passphrase = var.state_passphrase
    }

    method "aes_gcm" "passphrase" {
      keys = key_provider.pbkdf2.passphrase
    }

    state {
      method   = method.aes_gcm.passphrase
      enforced = true
    }

    plan {
      method   = method.aes_gcm.passphrase
      enforced = true
    }
  }
}
