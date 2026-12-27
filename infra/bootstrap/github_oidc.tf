resource "aws_iam_openid_connect_provider" "github" {
  url            = "https://token.actions.githubusercontent.com"
  client_id_list = ["sts.amazonaws.com"]
}

locals {
  # 名前だけの repo:ryoya-cre8or/nothing では一致しない。
  # このリポジトリのトークンは、所有者とリポジトリの ID を添えた形で出る。
  github_sub_prefix = "repo:ryoya-cre8or@81786482/nothing@1513291354"
}
