# Lambda に作らせない。Lambda が自分で作ると、保存期間が無期限になる。
resource "aws_cloudwatch_log_group" "api" {
  name              = "/aws/lambda/nothing-api"
  retention_in_days = 30
}
