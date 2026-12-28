locals {
  web_dir = "${path.module}/../../web"

  web_content_types = {
    css  = "text/css; charset=utf-8"
    html = "text/html; charset=utf-8"
    js   = "text/javascript; charset=utf-8"
    svg  = "image/svg+xml"
  }
}

resource "aws_s3_bucket" "web" {
  bucket_prefix = "nothing-app-web-"
}

resource "aws_s3_bucket_public_access_block" "web" {
  bucket = aws_s3_bucket.web.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_object" "web" {
  for_each = fileset(local.web_dir, "**")

  bucket = aws_s3_bucket.web.id
  key    = each.value
  source = "${local.web_dir}/${each.value}"
  etag   = filemd5("${local.web_dir}/${each.value}")

  # 知らない拡張子に既定の種類を当てない。application/octet-stream で置くと、ブラウザは画面として開かずにダウンロードする。
  content_type  = local.web_content_types[regex("[^.]+$", each.value)]
  cache_control = "no-cache"
}

data "aws_iam_policy_document" "web_bucket" {
  statement {
    sid       = "ReadFromSiteDistributionOnly"
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.web.arn}/*"]

    principals {
      type        = "Service"
      identifiers = ["cloudfront.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "AWS:SourceArn"
      values   = [aws_cloudfront_distribution.site.arn]
    }
  }
}

resource "aws_s3_bucket_policy" "web" {
  bucket = aws_s3_bucket.web.id
  policy = data.aws_iam_policy_document.web_bucket.json
}
