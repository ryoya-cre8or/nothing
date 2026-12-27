locals {
  account_id = nonsensitive(var.aws_account_id)

  app_roles_arn = "arn:aws:iam::${local.account_id}:role/nothing-app-*"
  ci_roles_arn  = "arn:aws:iam::${local.account_id}:role/nothing-ci-*"
}
