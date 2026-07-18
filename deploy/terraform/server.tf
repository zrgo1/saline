data "aws_ssm_parameter" "image" {
  name = "/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-arm64"
}

resource "aws_instance" "server" {
  ami                         = data.aws_ssm_parameter.image.insecure_value
  instance_type               = var.instance_type
  subnet_id                   = aws_subnet.public.id
  vpc_security_group_ids      = [aws_security_group.server.id]
  associate_public_ip_address = true # Until it has its fixed address.
  iam_instance_profile        = aws_iam_instance_profile.server.name

  user_data = templatefile("${path.module}/server.sh", {
    region     = var.region
    registry   = split("/", aws_ecr_repository.images["saline"].repository_url)[0]
    repository = var.repository
    bucket     = aws_s3_bucket.database.bucket
  })
  # Everything on the server can be made again, so a changed setup means a new one.
  user_data_replace_on_change = true

  credit_specification {
    cpu_credits = var.cpu_credits
  }

  metadata_options {
    http_tokens = "required"
    # One hop reaches the server but not its containers, so that nothing in the
    # cluster can use the server's AWS permissions.
    http_put_response_hop_limit = 1
  }

  root_block_device {
    volume_type = "gp3"
    volume_size = 40
    encrypted   = true
  }

  tags = { Name = "saline" }

  lifecycle {
    # Otherwise each new release of the system image would replace the server. To
    # update it: terraform apply -replace=aws_instance.server
    ignore_changes = [ami]
  }

  # The setup reads the passwords and needs the network.
  depends_on = [aws_ssm_parameter.database, aws_route_table_association.public, aws_iam_role_policy.server]
}

resource "aws_eip" "server" {
  domain     = "vpc"
  depends_on = [aws_internet_gateway.main]
  tags       = { Name = "saline" }
}

resource "aws_eip_association" "server" {
  allocation_id = aws_eip.server.id
  instance_id   = aws_instance.server.id
}
