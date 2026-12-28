locals {
  # 値は Terraform で管理しない。管理すると plan のたびに復号して読むことになり、pull_request から引き受けられる plan 用のロールに、決済の鍵を読む権限が要る。
  stripe_checkout_api_key_parameter = "/nothing/stripe/checkout-api-key"
}

data "aws_region" "current" {}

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

  statement {
    sid       = "ReadTotal"
    actions   = ["dynamodb:GetItem"]
    resources = [aws_dynamodb_table.main.arn]

    # テーブル全体を読ませない。会員の項目まで、公開の API の Lambda から読める必要は無い。
    condition {
      test     = "ForAllValues:StringEquals"
      variable = "dynamodb:LeadingKeys"
      values   = ["TOTAL"]
    }
  }

  # /nothing/stripe/* に広げない。Webhook の側の鍵まで、公開の API の Lambda から読める必要は無い。
  statement {
    sid       = "ReadStripeCheckoutApiKey"
    actions   = ["ssm:GetParameter"]
    resources = ["arn:aws:ssm:${data.aws_region.current.region}:${local.account_id}:parameter${local.stripe_checkout_api_key_parameter}"]
  }
}

resource "aws_iam_role_policy" "api" {
  name   = "api"
  role   = aws_iam_role.api.name
  policy = data.aws_iam_policy_document.api.json
}

# timeout を 3 秒のままにしない。申し込みは、鍵の読み込みと Stripe の呼び出し 2 回を待つ。
resource "aws_lambda_function" "api" {
  function_name = "nothing-api"
  role          = aws_iam_role.api.arn
  runtime       = "provided.al2023"
  architectures = ["arm64"]
  handler       = "bootstrap"
  memory_size   = 128
  timeout       = 10

  filename    = data.archive_file.api.output_path
  code_sha256 = data.archive_file.api.output_base64sha256

  environment {
    variables = {
      CHECKOUT_RETURN_URL      = "https://${aws_cloudfront_distribution.site.domain_name}/"
      STRIPE_API_KEY_PARAMETER = local.stripe_checkout_api_key_parameter
      TABLE_NAME               = aws_dynamodb_table.main.name
    }
  }

  logging_config {
    log_format = "Text"
    log_group  = aws_cloudwatch_log_group.api.name
  }
}
