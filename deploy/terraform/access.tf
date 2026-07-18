# What the server may do.
resource "aws_iam_role" "server" {
  name = "saline-server"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = "sts:AssumeRole"
      Principal = { Service = "ec2.amazonaws.com" }
    }]
  })
}

resource "aws_iam_instance_profile" "server" {
  name = "saline-server"
  role = aws_iam_role.server.name
}

resource "aws_iam_role_policy_attachment" "session_manager" {
  role       = aws_iam_role.server.name
  policy_arn = "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore"
}

data "aws_iam_policy_document" "server" {
  statement {
    sid       = "PullImages"
    actions   = ["ecr:BatchGetImage", "ecr:GetDownloadUrlForLayer", "ecr:BatchCheckLayerAvailability"]
    resources = [for r in aws_ecr_repository.images : r.arn]
  }
  statement {
    sid       = "LogInToRegistry"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"] # It cannot be limited.
  }
  statement {
    sid       = "ReadDatabaseCopies"
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.database.arn}/*"]
  }
  statement {
    sid     = "ReadPasswords"
    actions = ["ssm:GetParameter"]
    resources = concat([for p in aws_ssm_parameter.database : p.arn], [
      # Made by hand, so that Terraform never sees it.
      "arn:aws:ssm:${var.region}:${data.aws_caller_identity.current.account_id}:parameter/saline/github/deploy-key",
    ])
  }
}

resource "aws_iam_role_policy" "server" {
  name   = "saline"
  role   = aws_iam_role.server.id
  policy = data.aws_iam_policy_document.server.json
}

# GitHub Actions gets short-lived access to push images, and nothing else. Argo CD
# runs in the cluster and fetches releases itself, so GitHub needs no way in.
resource "aws_iam_openid_connect_provider" "github" {
  url            = "https://token.actions.githubusercontent.com"
  client_id_list = ["sts.amazonaws.com"]
}

resource "aws_iam_role" "github" {
  name = "saline-github"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = "sts:AssumeRoleWithWebIdentity"
      Principal = { Federated = aws_iam_openid_connect_provider.github.arn }
      Condition = {
        StringEquals = {
          "token.actions.githubusercontent.com:aud" = "sts.amazonaws.com"
          # Only the main branch, so a pull request cannot push images.
          "token.actions.githubusercontent.com:sub" = "${var.github_subject}:ref:refs/heads/master"
        }
      }
    }]
  })
}

data "aws_iam_policy_document" "github" {
  statement {
    sid = "PushImages"
    actions = [
      "ecr:BatchCheckLayerAvailability", "ecr:BatchGetImage", "ecr:CompleteLayerUpload", "ecr:DescribeImages",
      "ecr:GetDownloadUrlForLayer", "ecr:InitiateLayerUpload", "ecr:PutImage", "ecr:UploadLayerPart",
    ]
    resources = [for r in aws_ecr_repository.images : r.arn]
  }
  statement {
    sid       = "LogInToRegistry"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"]
  }
}

resource "aws_iam_role_policy" "github" {
  name   = "saline"
  role   = aws_iam_role.github.id
  policy = data.aws_iam_policy_document.github.json
}
