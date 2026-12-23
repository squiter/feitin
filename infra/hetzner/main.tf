locals {
  common_labels = {
    app        = "feitin"
    managed_by = "terraform"
  }
}

resource "hcloud_ssh_key" "feitin" {
  name       = "${var.server_name}-ssh"
  public_key = trimspace(var.ssh_public_key)
  labels     = local.common_labels
}

resource "hcloud_firewall" "feitin" {
  name   = "${var.server_name}-fw"
  labels = local.common_labels

  rule {
    direction   = "in"
    protocol    = "tcp"
    port        = "22"
    source_ips  = var.ssh_allowed_cidrs
    description = "SSH access"
  }

  rule {
    direction   = "in"
    protocol    = "tcp"
    port        = "80"
    source_ips  = ["0.0.0.0/0", "::/0"]
    description = "HTTP (Caddy ACME challenge & HTTPS redirect)"
  }

  rule {
    direction   = "in"
    protocol    = "tcp"
    port        = "443"
    source_ips  = ["0.0.0.0/0", "::/0"]
    description = "HTTPS (Caddy reverse proxy for Feitin)"
  }
}

resource "hcloud_volume" "feitin_data" {
  count    = var.attach_volume ? 1 : 0
  name     = "${var.server_name}-data"
  size     = var.volume_size_gb
  location = var.server_location
  format   = "ext4"
  labels   = local.common_labels
}

resource "hcloud_server" "feitin" {
  name         = var.server_name
  server_type  = var.server_type
  image        = var.server_image
  location     = var.server_location
  ssh_keys     = [hcloud_ssh_key.feitin.id]
  firewall_ids = [hcloud_firewall.feitin.id]
  labels       = local.common_labels

  public_net {
    ipv4_enabled = true
    ipv6_enabled = true
  }

  user_data = templatefile("${path.module}/cloud-init.yaml.tftpl", {
    feitin_domain     = var.feitin_domain
    vapid_subject     = var.vapid_subject
    tz                = var.tz
    feitin_image      = var.feitin_image
    registration_mode = var.registration_mode
    volume_device     = var.attach_volume ? hcloud_volume.feitin_data[0].linux_device : ""
  })
}

resource "hcloud_volume_attachment" "feitin_data" {
  count     = var.attach_volume ? 1 : 0
  volume_id = hcloud_volume.feitin_data[0].id
  server_id = hcloud_server.feitin.id
  automount = false
}
