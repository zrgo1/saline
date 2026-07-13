output "address" {
  description = "Point the domain's A record here."
  value       = aws_eip.server.public_ip
}

output "connect" {
  description = "Opens a shell on the server."
  value       = "aws ssm start-session --region ${var.region} --target ${aws_instance.server.id}"
}

output "registry" {
  value = split("/", aws_ecr_repository.images["saline"].repository_url)[0]
}

output "database_bucket" {
  value = aws_s3_bucket.database.bucket
}

output "github_role" {
  description = "GitHub Actions takes this role."
  value       = aws_iam_role.github.arn
}
