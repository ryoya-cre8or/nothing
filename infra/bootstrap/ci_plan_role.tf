data "aws_iam_policy_document" "ci_plan_trust" {
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]

    principals {
      type        = "Federated"
      identifiers = [aws_iam_openid_connect_provider.github.arn]
    }

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }

    # StringLike とワイルドカードにしない。タグや環境つきのジョブなど、想定していない起動元まで、
    # 状態ファイルを読めるこのロールを引き受けられるようになる。
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values = [
        "${local.github_sub_prefix}:pull_request",
        "${local.github_sub_prefix}:ref:refs/heads/main",
      ]
    }
  }
}

resource "aws_iam_role" "ci_plan" {
  name               = "nothing-ci-plan"
  assume_role_policy = data.aws_iam_policy_document.ci_plan_trust.json
}

data "aws_iam_policy_document" "ci_plan" {
  statement {
    sid     = "ReadStateBucket"
    actions = ["s3:Get*", "s3:List*"]
    resources = [
      aws_s3_bucket.tfstate.arn,
      "${aws_s3_bucket.tfstate.arn}/*",
    ]
  }

  statement {
    sid     = "ReadIam"
    actions = ["iam:Get*", "iam:List*"]
    resources = [
      aws_iam_openid_connect_provider.github.arn,
      aws_iam_policy.app_boundary.arn,
      local.ci_roles_arn,
      local.app_roles_arn,
    ]
  }

  # AWS 管理の ReadOnlyAccess にも、Get* の一律指定にもしない。
  # テーブルの項目、キューの中身、ログの本文、パラメータの値まで読めてしまう。
  statement {
    sid = "ReadAppConfig"
    actions = [
      "apigateway:GET",
      "cloudfront:Get*",
      "cloudfront:List*",
      "dynamodb:Describe*",
      "dynamodb:List*",
      "lambda:Get*",
      "lambda:List*",
      "logs:Describe*",
      "logs:List*",
      "sqs:GetQueueAttributes",
      "sqs:GetQueueUrl",
      "sqs:List*",
      "ssm:DescribeParameters",
      "ssm:ListTagsForResource",
      "wafv2:Get*",
      "wafv2:List*",
    ]
    resources = ["*"]
  }

  statement {
    sid       = "ReadAppBuckets"
    actions   = ["s3:Get*", "s3:List*"]
    resources = ["arn:aws:s3:::nothing-app-*"]
  }
}

resource "aws_iam_role_policy" "ci_plan" {
  name   = "plan"
  role   = aws_iam_role.ci_plan.name
  policy = data.aws_iam_policy_document.ci_plan.json
}
