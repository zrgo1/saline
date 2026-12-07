# Runs without an AWS account: terraform test
mock_provider "aws" {
  mock_data "aws_caller_identity" {
    defaults = { account_id = "123456789012" }
  }
  mock_data "aws_ec2_instance_type_offerings" {
    defaults = { locations = ["us-east-1b", "us-east-1a"] }
  }
  mock_data "aws_iam_policy_document" {
    defaults = { json = "{}" }
  }
  mock_resource "aws_ecr_repository" {
    defaults = {
      arn            = "arn:aws:ecr:us-east-1:123456789012:repository/saline"
      repository_url = "123456789012.dkr.ecr.us-east-1.amazonaws.com/saline"
    }
  }
  mock_resource "aws_iam_openid_connect_provider" {
    defaults = { arn = "arn:aws:iam::123456789012:oidc-provider/token.actions.githubusercontent.com" }
  }
}

variables {
  budget_email = "someone@example.com"
}

run "defaults" {
  command = apply

  assert {
    condition     = aws_instance.server.credit_specification[0].cpu_credits == "standard"
    error_message = "A busy server must not cost extra unless asked to."
  }
  assert {
    condition     = toset([for r in aws_vpc_security_group_ingress_rule.web : r.from_port]) == toset([80, 443])
    error_message = "Only web traffic may come in."
  }
  assert {
    condition     = aws_instance.server.metadata_options[0].http_put_response_hop_limit == 1
    error_message = "Containers must not reach the server's AWS permissions."
  }
  assert {
    condition     = strcontains(aws_iam_role.github.assume_role_policy, "repo:zrgo1@127472814/saline@1511712866:ref:refs/heads/master\"")
    error_message = "Only the main branch of the repository may push images."
  }
  assert {
    condition     = strcontains(aws_instance.server.user_data, "matchImages: [\"123456789012.dkr.ecr.us-east-1.amazonaws.com\"]")
    error_message = "The server must be able to pull from the registry."
  }
  assert {
    condition = toset(flatten([for s in data.aws_iam_policy_document.release.statement : s.actions if s.effect != "Deny" && s.actions != null])) == toset([
      "s3:PutObject", "s3:AbortMultipartUpload", "s3:ListMultipartUploadParts", "s3:GetObject", "s3:GetObjectVersion",
      "s3:ListBucket", "s3:ListBucketVersions", "ssm:SendCommand", "ssm:GetCommandInvocation", "ec2:DescribeInstances",
      "cloudwatch:GetMetricStatistics",
    ])
    error_message = "The release user may do nothing else. It must never delete copies or change users."
  }
}

run "rejects_other_credit_modes" {
  command = plan
  variables {
    cpu_credits = "free"
  }
  expect_failures = [var.cpu_credits]
}
