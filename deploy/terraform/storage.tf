# Copies of the finished database. A new server is filled from here.
resource "aws_s3_bucket" "database" {
  bucket = "saline-database-${data.aws_caller_identity.current.account_id}"
}

resource "aws_s3_bucket_public_access_block" "database" {
  bucket                  = aws_s3_bucket.database.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_versioning" "database" {
  bucket = aws_s3_bucket.database.id
  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "database" {
  bucket = aws_s3_bucket_versioning.database.id
  rule {
    id     = "old-copies"
    status = "Enabled"
    filter {}
    noncurrent_version_expiration {
      noncurrent_days           = 30
      newer_noncurrent_versions = 3
    }
    abort_incomplete_multipart_upload {
      days_after_initiation = 3
    }
  }
}

resource "aws_ecr_repository" "images" {
  for_each             = toset(["saline", "saline-embeddings"])
  name                 = each.key
  image_tag_mutability = "IMMUTABLE"
  image_scanning_configuration {
    scan_on_push = true
  }
}

resource "aws_ecr_lifecycle_policy" "images" {
  for_each   = aws_ecr_repository.images
  repository = each.value.name
  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "Keep enough images to roll back"
      selection    = { tagStatus = "any", countType = "imageCountMoreThan", countNumber = 10 }
      action       = { type = "expire" }
    }]
  })
}

# Terraform makes these passwords and passes them on without keeping them in its
# state. Raise the version to replace one.
ephemeral "random_password" "database" {
  for_each = local.passwords
  length   = 32
  special  = false # They are used in a URL.
}

resource "aws_ssm_parameter" "database" {
  for_each         = local.passwords
  name             = "/saline/database/${each.key}-password"
  type             = "SecureString"
  value_wo         = ephemeral.random_password.database[each.key].result
  value_wo_version = 1
}

locals {
  passwords = toset(["admin", "reader"])
}
