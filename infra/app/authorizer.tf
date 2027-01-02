data "archive_file" "authorizer" {
  type             = "zip"
  source_file      = "${path.module}/../../dist/authorizer/bootstrap"
  output_path      = "${path.module}/../../dist/authorizer.zip"
  output_file_mode = "0755"
}

resource "aws_iam_role" "authorizer" {
  name                 = "nothing-app-authorizer"
  assume_role_policy   = data.aws_iam_policy_document.api_assume_role.json
  permissions_boundary = local.app_boundary_arn
}

data "aws_iam_policy_document" "authorizer" {
  statement {
    sid       = "WriteLogs"
    actions   = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["${aws_cloudwatch_log_group.authorizer.arn}:*"]
  }

  statement {
    sid       = "ReadOriginVerifyParameters"
    actions   = ["ssm:GetParameters"]
    resources = [for parameter in aws_ssm_parameter.origin_verify : parameter.arn]
  }
}

resource "aws_iam_role_policy" "authorizer" {
  name   = "authorizer"
  role   = aws_iam_role.authorizer.name
  policy = data.aws_iam_policy_document.authorizer.json
}

resource "aws_lambda_function" "authorizer" {
  function_name = "nothing-authorizer"
  role          = aws_iam_role.authorizer.arn
  runtime       = "provided.al2023"
  architectures = ["arm64"]
  handler       = "bootstrap"
  memory_size   = 128
  timeout       = 3

  filename    = data.archive_file.authorizer.output_path
  code_sha256 = data.archive_file.authorizer.output_base64sha256

  environment {
    variables = {
      # 値そのものを渡さない。環境変数は、関数の設定を読める人すべてに平文で見える。
      ORIGIN_VERIFY_PARAMETERS = join(",", [for accepted in local.origin_verify_accepted_versions : aws_ssm_parameter.origin_verify[accepted].name])
    }
  }

  logging_config {
    log_format = "Text"
    log_group  = aws_cloudwatch_log_group.authorizer.name
  }
}

resource "aws_apigatewayv2_authorizer" "origin_verify" {
  api_id                            = aws_apigatewayv2_api.api.id
  name                              = "origin-verify"
  authorizer_type                   = "REQUEST"
  authorizer_uri                    = aws_lambda_function.authorizer.invoke_arn
  authorizer_payload_format_version = "2.0"
  enable_simple_responses           = true
  authorizer_result_ttl_in_seconds  = 300

  # identity_sources を外さない。外すと、ヘッダーの無いリクエストでも Lambda が呼ばれ、結果のキャッシュも使えなくなる。
  identity_sources = ["$request.header.${local.origin_verify_header}"]
}

resource "aws_lambda_permission" "authorizer" {
  statement_id  = "AllowInvokeFromApiGatewayAuthorizer"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.authorizer.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.api.execution_arn}/authorizers/${aws_apigatewayv2_authorizer.origin_verify.id}"
}
