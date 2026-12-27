locals {
  account_id       = nonsensitive(var.aws_account_id)
  app_boundary_arn = "arn:aws:iam::${local.account_id}:policy/nothing-app-boundary"
}
