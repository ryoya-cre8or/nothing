data "aws_caller_identity" "current" {}

locals {
  # var.aws_account_id は使わない。sensitive なので、ポリシーの差分が plan でまるごと隠れる。
  account_id = data.aws_caller_identity.current.account_id

  app_roles_arn = "arn:aws:iam::${local.account_id}:role/nothing-app-*"
  ci_roles_arn  = "arn:aws:iam::${local.account_id}:role/nothing-ci-*"
}
