locals {
  origin_verify_header = "x-origin-verify"

  # 受け付ける番号と送る番号を、1 つの変更で同時に切り替えない。CloudFront の反映には数分かかり、その間は古い値を送るエッジが残る。
  origin_verify_accepted_versions = ["1"]
  origin_verify_sent_version      = "1"
}

resource "random_password" "origin_verify" {
  for_each = toset(local.origin_verify_accepted_versions)

  length = 48
  # 記号を入れない。強さは長さで足りていて、記号は確認のときにシェルで解釈される。
  special = false
}

resource "aws_ssm_parameter" "origin_verify" {
  for_each = toset(local.origin_verify_accepted_versions)

  name = "/nothing/cloudfront/origin-verify/${each.key}"
  type = "SecureString"
  # value_wo にしない。同じ値が CloudFront の custom_header から状態ファイルに入るので、隠す効果が無い。
  value = random_password.origin_verify[each.key].result
}
