resource "aws_sqs_queue" "stripe_events_dlq" {
  name                    = "nothing-stripe-events-dlq"
  sqs_managed_sse_enabled = true

  # 元のキューと同じ 4 日にしない。標準キューの期限は最初に入れた時刻から数えるので、同じだと DLQ へ移った直後に消える。
  message_retention_seconds = 1209600
}

resource "aws_sqs_queue" "stripe_events" {
  name                    = "nothing-stripe-events"
  sqs_managed_sse_enabled = true

  # 既定の 30 秒にしない。処理用の Lambda のタイムアウト（10 秒）の 6 倍より短いと、処理中のメッセージがもう一度配られる。
  visibility_timeout_seconds = 60

  redrive_policy = jsonencode({
    deadLetterTargetArn = aws_sqs_queue.stripe_events_dlq.arn
    maxReceiveCount     = 5
  })
}

resource "aws_sqs_queue_redrive_allow_policy" "stripe_events_dlq" {
  queue_url = aws_sqs_queue.stripe_events_dlq.id

  redrive_allow_policy = jsonencode({
    redrivePermission = "byQueue"
    sourceQueueArns   = [aws_sqs_queue.stripe_events.arn]
  })
}
