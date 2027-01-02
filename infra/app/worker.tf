locals {
  # 値は Terraform で管理しない。管理すると plan のたびに復号して読むことになり、pull_request から引き受けられる plan 用のロールに、Stripe の鍵を読む権限が要る。
  stripe_api_key_parameter = "/nothing/stripe/api-key"
}

data "archive_file" "worker" {
  type             = "zip"
  source_file      = "${path.module}/../../dist/worker/bootstrap"
  output_path      = "${path.module}/../../dist/worker.zip"
  output_file_mode = "0755"
}

resource "aws_iam_role" "worker" {
  name                 = "nothing-app-worker"
  assume_role_policy   = data.aws_iam_policy_document.api_assume_role.json
  permissions_boundary = local.app_boundary_arn
}

data "aws_iam_policy_document" "worker" {
  statement {
    sid       = "WriteLogs"
    actions   = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["${aws_cloudwatch_log_group.worker.arn}:*"]
  }

  # 送る権限は渡さない。キューに入れてよいのは、署名を確かめた受信用の Lambda だけ。
  statement {
    sid       = "ReceiveStripeEvents"
    actions   = ["sqs:ReceiveMessage", "sqs:DeleteMessage", "sqs:GetQueueAttributes"]
    resources = [aws_sqs_queue.stripe_events.arn]
  }

  # dynamodb:* にしない。台帳がいま使うのは、項目を置くこと、累計に足すこと、返金の記録を読むことだけ。
  statement {
    sid       = "ReadAndWriteLedger"
    actions   = ["dynamodb:GetItem", "dynamodb:PutItem", "dynamodb:UpdateItem"]
    resources = [aws_dynamodb_table.main.arn]
  }

  statement {
    sid       = "ReadStripeApiKey"
    actions   = ["ssm:GetParameter"]
    resources = ["arn:aws:ssm:${aws_sqs_queue.stripe_events.region}:${local.account_id}:parameter${local.stripe_api_key_parameter}"]
  }
}

resource "aws_iam_role_policy" "worker" {
  name   = "worker"
  role   = aws_iam_role.worker.name
  policy = data.aws_iam_policy_document.worker.json
}

resource "aws_lambda_function" "worker" {
  function_name = "nothing-worker"
  role          = aws_iam_role.worker.arn
  runtime       = "provided.al2023"
  architectures = ["arm64"]
  handler       = "bootstrap"
  memory_size   = 128
  # 10 秒より長くしない。キューの visibility timeout（60 秒）は、この 6 倍以上にするよう AWS が薦めている。
  timeout = 10

  filename    = data.archive_file.worker.output_path
  code_sha256 = data.archive_file.worker.output_base64sha256

  environment {
    variables = {
      STRIPE_API_KEY_PARAMETER = local.stripe_api_key_parameter
      TABLE_NAME               = aws_dynamodb_table.main.name
    }
  }

  logging_config {
    log_format = "Text"
    log_group  = aws_cloudwatch_log_group.worker.name
  }
}

resource "aws_lambda_event_source_mapping" "stripe_events" {
  event_source_arn = aws_sqs_queue.stripe_events.arn
  function_name    = aws_lambda_function.worker.arn

  # 既定の 10 件にしない。1 件の失敗で、同じ回に受け取ったほかのメッセージまで配り直される。
  batch_size = 1

  # 既定のままにしない。SQS につないだ Lambda は最初から 5 つ並んで動き、アカウント全体の同時実行の上限（10）の半分を使う。
  scaling_config {
    maximum_concurrency = 2
  }
}
