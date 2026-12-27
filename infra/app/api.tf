data "archive_file" "api" {
  type             = "zip"
  source_file      = "${path.module}/../../dist/api/bootstrap"
  output_path      = "${path.module}/../../dist/api.zip"
  output_file_mode = "0755"
}

data "aws_iam_policy_document" "api_assume_role" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["lambda.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "api" {
  name                 = "nothing-app-api"
  assume_role_policy   = data.aws_iam_policy_document.api_assume_role.json
  permissions_boundary = local.app_boundary_arn
}

data "aws_iam_policy_document" "api" {
  statement {
    sid       = "WriteLogs"
    actions   = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["${aws_cloudwatch_log_group.api.arn}:*"]
  }
}

resource "aws_iam_role_policy" "api" {
  name   = "api"
  role   = aws_iam_role.api.name
  policy = data.aws_iam_policy_document.api.json
}

resource "aws_lambda_function" "api" {
  function_name = "nothing-api"
  role          = aws_iam_role.api.arn
  runtime       = "provided.al2023"
  architectures = ["arm64"]
  handler       = "bootstrap"
  memory_size   = 128
  timeout       = 3

  filename    = data.archive_file.api.output_path
  code_sha256 = data.archive_file.api.output_base64sha256

  logging_config {
    log_format = "Text"
    log_group  = aws_cloudwatch_log_group.api.name
  }
}
