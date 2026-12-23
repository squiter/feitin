output "server_ipv4" {
  description = "Public IPv4 address of the Feitin Hetzner server."
  value       = hcloud_server.feitin.ipv4_address
}

output "server_ipv6" {
  description = "Public IPv6 address of the Feitin Hetzner server."
  value       = hcloud_server.feitin.ipv6_address
}

output "feitin_url" {
  description = "HTTPS URL where Feitin will be reachable once DNS points to the server."
  value       = "https://${var.feitin_domain}"
}

output "ssh_command" {
  description = "SSH command to connect to the server."
  value       = "ssh root@${hcloud_server.feitin.ipv4_address}"
}

output "dns_records_hint" {
  description = "Create these DNS records at your registrar so Caddy can issue a Let's Encrypt certificate."
  value = {
    A    = "${var.feitin_domain} -> ${hcloud_server.feitin.ipv4_address}"
    AAAA = "${var.feitin_domain} -> ${hcloud_server.feitin.ipv6_address}"
  }
}
