locals {
  # 値は Terraform で管理しない。管理すると plan のたびに復号して読むことになり、pull_request から引き受けられる plan 用のロールに、署名用の秘密を読む権限が要る。
  stripe_webhook_signing_secret_parameter = "/nothing/stripe/webhook-signing-secret"
}

data "archive_file" "webhook" {
  type             = "zip"
  source_file      = "${path.module}/../../dist/webhook/bootstrap"
  output_path      = "${path.module}/../../dist/webhook.zip"
  output_file_mode = "0755"
}

resource "aws_iam_role" "webhook" {
  name                 = "nothing-app-webhook"
  assume_role_policy   = data.aws_iam_policy_document.api_assume_role.json
  permissions_boundary = local.app_boundary_arn
}

data "aws_iam_policy_document" "webhook" {
  statement {
    sid       = "WriteLogs"
    actions   = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["${aws_cloudwatch_log_group.webhook.arn}:*"]
  }

  # 受け取る権限は渡さない。キューから読んで処理するのは、別の Lambda の仕事。
  statement {
    sid       = "SendStripeEvents"
    actions   = ["sqs:SendMessage"]
    resources = [aws_sqs_queue.stripe_events.arn]
  }

  # /nothing/stripe/* に広げない。Stripe を呼ぶための鍵まで、外から呼ばれる Lambda が読める必要は無い。
  statement {
    sid       = "ReadSigningSecret"
    actions   = ["ssm:GetParameter"]
    resources = ["arn:aws:ssm:${aws_sqs_queue.stripe_events.region}:${local.account_id}:parameter${local.stripe_webhook_signing_secret_parameter}"]
  }
}

resource "aws_iam_role_policy" "webhook" {
  name   = "webhook"
  role   = aws_iam_role.webhook.name
  policy = data.aws_iam_policy_document.webhook.json
}

resource "aws_lambda_function" "webhook" {
  function_name = "nothing-webhook"
  role          = aws_iam_role.webhook.arn
  runtime       = "provided.al2023"
  architectures = ["arm64"]
  handler       = "bootstrap"
  memory_size   = 128
  # ほかの Lambda と同じ 3 秒にしない。起動した直後の 1 件は、秘密の読み込みとキューへの送信の 2 つの通信を待つ。
  timeout = 10

  filename    = data.archive_file.webhook.output_path
  code_sha256 = data.archive_file.webhook.output_base64sha256

  environment {
    variables = {
      EVENTS_QUEUE_URL         = aws_sqs_queue.stripe_events.url
      SIGNING_SECRET_PARAMETER = local.stripe_webhook_signing_secret_parameter
    }
  }

  logging_config {
    log_format = "Text"
    log_group  = aws_cloudwatch_log_group.webhook.name
  }
}

resource "aws_apigatewayv2_integration" "webhook" {
  api_id                 = aws_apigatewayv2_api.api.id
  integration_type       = "AWS_PROXY"
  integration_method     = "POST"
  integration_uri        = aws_lambda_function.webhook.invoke_arn
  payload_format_version = "2.0"
}

# オーソライザーを外さない。外すと、API Gateway の URL を直接たたけば、CloudFront の WAF を通らずに Lambda まで届く。
resource "aws_apigatewayv2_route" "post_stripe_webhook" {
  api_id    = aws_apigatewayv2_api.api.id
  route_key = "POST /api/webhooks/stripe"
  target    = "integrations/${aws_apigatewayv2_integration.webhook.id}"

  authorization_type = "CUSTOM"
  authorizer_id      = aws_apigatewayv2_authorizer.origin_verify.id
}

resource "aws_lambda_permission" "webhook_api_gateway" {
  statement_id  = "AllowInvokeFromApiGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.webhook.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.api.execution_arn}/*/*"
}
