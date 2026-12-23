variable "feitin_domain" {
  description = "Public FQDN where Feitin will be served over HTTPS (e.g. feitin.example.com). Pass via TF_VAR_feitin_domain."
  type        = string

  validation {
    condition     = can(regex("^[a-zA-Z0-9.-]+\\.[a-zA-Z]{2,}$", var.feitin_domain))
    error_message = "feitin_domain must be a valid hostname (without https://)."
  }
}

variable "vapid_subject" {
  description = "Web Push VAPID contact URI (e.g. mailto:you@example.com). Pass via TF_VAR_vapid_subject."
  type        = string

  validation {
    condition     = startswith(var.vapid_subject, "mailto:") || startswith(var.vapid_subject, "https://")
    error_message = "vapid_subject must start with mailto: or https://."
  }
}

variable "ssh_public_key" {
  description = "SSH public key installed on the Hetzner server for root access. Pass via TF_VAR_ssh_public_key."
  type        = string
}

variable "server_name" {
  description = "Hetzner Cloud server and resource name prefix."
  type        = string
  default     = "feitin"
}

variable "server_type" {
  description = "Hetzner Cloud server type (e.g. cax11 ARM64 or cx22 x86_64)."
  type        = string
  default     = "cax11"
}

variable "server_location" {
  description = "Hetzner Cloud datacenter location (fsn1, nbg1, hel1, ash, hil)."
  type        = string
  default     = "fsn1"
}

variable "server_image" {
  description = "Base OS image for the Hetzner server."
  type        = string
  default     = "ubuntu-24.04"
}

variable "ssh_allowed_cidrs" {
  description = "CIDR blocks allowed to reach SSH port 22. Restrict to your IP/VPN for tighter security."
  type        = list(string)
  default     = ["0.0.0.0/0", "::/0"]
}

variable "tz" {
  description = "IANA timezone for the Feitin container and daily SQLite backup cron (e.g. America/Sao_Paulo or UTC)."
  type        = string
  default     = "UTC"
}

variable "feitin_image" {
  description = "Container image tag to deploy."
  type        = string
  default     = "ghcr.io/squiter/feitin:latest"
}

variable "registration_mode" {
  description = "Feitin registration mode: invite (recommended), open, or closed."
  type        = string
  default     = "invite"

  validation {
    condition     = contains(["invite", "open", "closed"], var.registration_mode)
    error_message = "registration_mode must be one of: invite, open, closed."
  }
}

variable "attach_volume" {
  description = "Attach a separate Hetzner Cloud Volume for /opt/feitin/data so SQLite data survives VM rebuilds."
  type        = bool
  default     = false
}

variable "volume_size_gb" {
  description = "Size in GB of the optional Hetzner Cloud Volume (minimum 10 GB)."
  type        = number
  default     = 10

  validation {
    condition     = var.volume_size_gb >= 10
    error_message = "Hetzner Cloud Volumes require at least 10 GB."
  }
}
