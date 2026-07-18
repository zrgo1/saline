variable "region" {
  type    = string
  default = "us-east-1"
}

variable "instance_type" {
  description = "An ARM instance type. The images are built for ARM only."
  type        = string
  default     = "t4g.large"
}

variable "cpu_credits" {
  description = "With standard, a busy server slows down. With unlimited, it costs extra instead. A new server has no credits saved, so set it up as unlimited."
  type        = string
  default     = "standard"
  validation {
    condition     = contains(["standard", "unlimited"], var.cpu_credits)
    error_message = "Use standard or unlimited."
  }
}

variable "monthly_budget" {
  description = "US dollars. Going over it sends an email and stops nothing."
  type        = number
  default     = 65
}

variable "budget_email" {
  description = "Gets the budget alerts."
  type        = string
}

variable "repository" {
  description = "Argo CD reads the production branch here. A private repository needs a deploy key in the parameter /saline/github/deploy-key."
  type        = string
  default     = "git@github.com:zrgo1/saline.git"
}

variable "github_subject" {
  description = "How GitHub names the repository to AWS: gh api repos/OWNER/REPO/actions/oidc/customization/sub"
  type        = string
  default     = "repo:zrgo1@127472814/saline@1511712866"
}
