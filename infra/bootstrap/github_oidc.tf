resource "aws_iam_openid_connect_provider" "github" {
  url            = "https://token.actions.githubusercontent.com"
  client_id_list = ["sts.amazonaws.com"]
}

locals {
  github_owner         = "ryoya-cre8or"
  github_owner_id      = 81786482
  github_repository    = "nothing"
  github_repository_id = 1513291354

  github_sub_prefix = "repo:${local.github_owner}@${local.github_owner_id}/${local.github_repository}@${local.github_repository_id}"
}
