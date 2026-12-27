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

    # StringLike とワイルドカードにしない。main への push や環境つきのジョブまで、
    # 状態ファイルを読めるこのロールを引き受けられるようになる。
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = ["${local.github_sub_prefix}:pull_request"]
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

  # AWS 管理の ReadOnlyAccess は付けない。あとで SSM に置く秘密の値まで読めてしまう。
  statement {
    sid     = "ReadBootstrapIam"
    actions = ["iam:Get*", "iam:List*"]
    resources = [
      aws_iam_openid_connect_provider.github.arn,
      aws_iam_role.ci_plan.arn,
    ]
  }
}

resource "aws_iam_role_policy" "ci_plan" {
  name   = "plan"
  role   = aws_iam_role.ci_plan.name
  policy = data.aws_iam_policy_document.ci_plan.json
}
