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

  statement {
    sid = "ReadAppConfig"
    actions = [
      "apigateway:GET",
      "cloudfront:DescribeFunction",
      "cloudfront:Get*",
      "cloudfront:List*",
      "cloudwatch:DescribeAlarms",
      "cloudwatch:ListTagsForResource",
      "dynamodb:Describe*",
      "dynamodb:List*",
      "lambda:Get*",
      "lambda:List*",
      "logs:Describe*",
      "logs:List*",
      "pricingplanmanager:GetSubscription",
      "pricingplanmanager:ListSubscriptions",
      "sns:GetTopicAttributes",
      "sns:ListTagsForResource",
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

  # /nothing/* に広げない。このロールは pull_request の実行から引き受けられ、決済の鍵も /nothing/ の下に置く。
  statement {
    sid       = "ReadOriginVerifyParameters"
    actions   = ["ssm:GetParameter"]
    resources = ["arn:aws:ssm:*:${local.account_id}:parameter/nothing/cloudfront/origin-verify/*"]
  }
}

resource "aws_iam_role_policy" "ci_plan" {
  name   = "plan"
  role   = aws_iam_role.ci_plan.name
  policy = data.aws_iam_policy_document.ci_plan.json
}
