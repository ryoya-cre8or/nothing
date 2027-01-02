locals {
  # トピックは infra/bootstrap にある。ここで作らないのは、宛先のメールの購読を人が手で付けるため。apply のたびに作り直されると、購読が外れる。
  alerts_topic_arn = "arn:aws:sns:${aws_sqs_queue.stripe_events.region}:${local.account_id}:nothing-alerts"
}

# 元のキューの件数では見ない。処理の待ちで一時的に増えるのは正常で、5 回失敗して DLQ に移ったものだけが、人の手を要る。
resource "aws_cloudwatch_metric_alarm" "stripe_events_dlq_not_empty" {
  alarm_name        = "nothing-stripe-events-dlq-not-empty"
  alarm_description = "Stripe の通知が 5 回処理に失敗して DLQ に移った。原因を直してから、DLQ のメッセージを元のキューへ戻す。"

  namespace   = "AWS/SQS"
  metric_name = "ApproximateNumberOfMessagesVisible"
  dimensions = {
    QueueName = aws_sqs_queue.stripe_events_dlq.name
  }

  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1
  # データが無い間を異常にしない。SQS は、6 時間使われていないキューの指標を出さなくなる。
  treat_missing_data = "notBreaching"

  alarm_actions = [local.alerts_topic_arn]
}

resource "aws_cloudwatch_metric_alarm" "stripe_events_stuck" {
  alarm_name        = "nothing-stripe-events-stuck"
  alarm_description = "Stripe の通知が 15 分以上キューに残っている。処理用の Lambda が動いているかを見る。"

  namespace   = "AWS/SQS"
  metric_name = "ApproximateAgeOfOldestMessage"
  dimensions = {
    QueueName = aws_sqs_queue.stripe_events.name
  }

  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 1
  comparison_operator = "GreaterThanThreshold"
  threshold           = 900
  treat_missing_data  = "notBreaching"

  alarm_actions = [local.alerts_topic_arn]
}

# 署名が合わずに断った分（400）は数えない。Errors に入るのは、秘密を読めない、キューに入れられない、といったこちらの側の失敗だけ。
resource "aws_cloudwatch_metric_alarm" "webhook_errors" {
  alarm_name        = "nothing-webhook-errors"
  alarm_description = "Stripe の Webhook を受ける Lambda が失敗を返した。Stripe は送り直すので、すぐには失われない。"

  namespace   = "AWS/Lambda"
  metric_name = "Errors"
  dimensions = {
    FunctionName = aws_lambda_function.webhook.function_name
  }

  statistic           = "Sum"
  period              = 60
  evaluation_periods  = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1
  treat_missing_data  = "notBreaching"

  alarm_actions = [local.alerts_topic_arn]
}
