terraform {
  required_version = ">= 1.6.0"

  required_providers {
    hcloud = {
      source  = "hetznercloud/hcloud"
      version = "~> 1.72"
    }
  }
}

# Reads HCLOUD_TOKEN automatically from the environment.
provider "hcloud" {}
