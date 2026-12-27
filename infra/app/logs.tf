resource "aws_cloudwatch_log_group" "api" {
  name              = "/aws/lambda/nothing-api"
  retention_in_days = 30
}
