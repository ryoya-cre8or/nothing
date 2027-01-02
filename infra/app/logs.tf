resource "aws_cloudwatch_log_group" "api" {
  name              = "/aws/lambda/nothing-api"
  retention_in_days = 30
}

resource "aws_cloudwatch_log_group" "authorizer" {
  name              = "/aws/lambda/nothing-authorizer"
  retention_in_days = 30
}

resource "aws_cloudwatch_log_group" "webhook" {
  name              = "/aws/lambda/nothing-webhook"
  retention_in_days = 30
}

resource "aws_cloudwatch_log_group" "worker" {
  name              = "/aws/lambda/nothing-worker"
  retention_in_days = 30
}
