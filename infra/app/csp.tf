# 自作のレスポンスヘッダーポリシーで付けない。定額プランの Free では、自作のポリシーを使えない。
# HTML の meta 要素でも付けない。meta 要素では frame-ancestors が効かない。
resource "aws_cloudfront_function" "csp" {
  name    = "nothing-csp"
  runtime = "cloudfront-js-2.0"
  publish = true
  code    = file("${path.module}/functions/csp.js")
}
