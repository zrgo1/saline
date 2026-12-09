# A person signs in as this user to get and upload papers and look after the server, so that
# nobody needs the root user for it. Its password and MFA device are set by hand in the
# console. It has no access keys: `aws login` gives out short-lived ones.
resource "aws_iam_user" "release" {
  name          = "saline-release"
  force_destroy = true # Otherwise the password and MFA device block its removal.
}

resource "aws_iam_user_policy_attachment" "release_login" {
  user       = aws_iam_user.release.name
  policy_arn = "arn:aws:iam::aws:policy/SignInLocalDevelopmentAccess"
}

data "aws_iam_policy_document" "release" {
  # Versioning keeps the copy that an upload replaces, and this user cannot delete it.
  statement {
    sid = "UploadDatabase"
    actions = [
      "s3:PutObject", "s3:AbortMultipartUpload", "s3:ListMultipartUploadParts",
      "s3:GetObject", "s3:GetObjectVersion",
    ]
    resources = ["${aws_s3_bucket.database.arn}/saline.dump"]
  }
  statement {
    sid       = "ListDatabaseCopies"
    actions   = ["s3:ListBucket", "s3:ListBucketVersions"]
    resources = [aws_s3_bucket.database.arn]
  }
  # Commands run as root on the server, so this user can also do whatever
  # aws_iam_role.server may. The tag finds the server again after it is replaced.
  statement {
    sid       = "RunCommands"
    actions   = ["ssm:SendCommand"]
    resources = ["arn:aws:ssm:${var.region}::document/AWS-RunShellScript"]
  }
  statement {
    sid       = "RunCommandsOnServer"
    actions   = ["ssm:SendCommand"]
    resources = ["arn:aws:ec2:${var.region}:${data.aws_caller_identity.current.account_id}:instance/*"]
    condition {
      test     = "StringEquals"
      variable = "ssm:resourceTag/project"
      values   = ["saline"]
    }
  }
  statement {
    sid       = "ReadStatus"
    actions   = ["ssm:GetCommandInvocation", "ec2:DescribeInstances", "cloudwatch:GetMetricStatistics"]
    resources = ["*"] # They cannot be limited.
  }
  # arXiv's bulk data, a public bucket that bills whoever reads it.
  statement {
    sid       = "ReadPapers"
    actions   = ["s3:GetObject"]
    resources = ["arn:aws:s3:::arxiv/src/*"]
  }
  statement {
    sid         = "RequireMFA"
    effect      = "Deny"
    not_actions = ["signin:*"]
    resources   = ["*"]
    condition {
      test     = "BoolIfExists" # Also denies when it is unknown.
      variable = "aws:MultiFactorAuthPresent"
      values   = ["false"]
    }
  }
}

resource "aws_iam_user_policy" "release" {
  name   = "saline"
  user   = aws_iam_user.release.name
  policy = data.aws_iam_policy_document.release.json
}
