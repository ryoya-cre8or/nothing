# メールの購読を Terraform で作らない。宛先のメールアドレスが、公開リポジトリと状態ファイルに残る。
# 暗号化に aws/sns の鍵を使わない。AWS が管理する鍵では、CloudWatch のアラームがこのトピックに発行できない。
resource "aws_sns_topic" "alerts" {
  name = "nothing-alerts"
}
