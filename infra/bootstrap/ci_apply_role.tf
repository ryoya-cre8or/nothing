data "aws_iam_policy_document" "ci_apply_trust" {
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
      values   = ["${local.github_sub_prefix}:environment:production"]
    }

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:ref"
      values   = ["refs/heads/main"]
    }
  }
}

resource "aws_iam_role" "ci_apply" {
  name               = "nothing-ci-apply"
  assume_role_policy = data.aws_iam_policy_document.ci_apply_trust.json
}

data "aws_iam_policy_document" "ci_apply" {
  statement {
    sid       = "ListAppState"
    actions   = ["s3:ListBucket"]
    resources = [aws_s3_bucket.tfstate.arn]

    condition {
      test     = "StringLike"
      variable = "s3:prefix"
      values   = ["app/*"]
    }
  }

  statement {
    sid       = "WriteAppState"
    actions   = ["s3:GetObject", "s3:PutObject"]
    resources = ["${aws_s3_bucket.tfstate.arn}/app/terraform.tfstate"]
  }

  statement {
    sid       = "LockAppState"
    actions   = ["s3:GetObject", "s3:PutObject", "s3:DeleteObject"]
    resources = ["${aws_s3_bucket.tfstate.arn}/app/terraform.tfstate.tflock"]
  }

  statement {
    sid = "ManageApp"
    actions = [
      "apigateway:*",
      "cloudfront:*",
      "dynamodb:*",
      "lambda:*",
      "logs:*",
      "sqs:*",
      "wafv2:*",
    ]
    resources = ["*"]
  }

  statement {
    sid = "ManageAppAlarms"
    actions = [
      "cloudwatch:DeleteAlarms",
      "cloudwatch:PutMetricAlarm",
      "cloudwatch:TagResource",
      "cloudwatch:UntagResource",
    ]
    resources = ["arn:aws:cloudwatch:*:${local.account_id}:alarm:nothing-*"]
  }

  statement {
    sid       = "ReadAlarms"
    actions   = ["cloudwatch:DescribeAlarms", "cloudwatch:ListTagsForResource"]
    resources = ["*"]
  }

  statement {
    sid       = "ManageAppBuckets"
    actions   = ["s3:*"]
    resources = ["arn:aws:s3:::nothing-app-*"]
  }

  statement {
    sid       = "ManageAppParameters"
    actions   = ["ssm:*"]
    resources = ["arn:aws:ssm:*:${local.account_id}:parameter/nothing/*"]
  }

  statement {
    sid       = "DescribeParameters"
    actions   = ["ssm:DescribeParameters"]
    resources = ["*"]
  }

  statement {
    sid = "SubscribeToFlatRatePlan"
    actions = [
      "pricingplanmanager:CancelSubscription",
      "pricingplanmanager:CreateSubscription",
      "pricingplanmanager:GetSubscription",
      "pricingplanmanager:ListSubscriptions",
    ]
    resources = ["*"]
  }

  # pricingplanmanager の操作ではないが外さない。CreateSubscription は、利用量とプランの対象かどうかを呼び出し元の権限で確かめる。
  statement {
    sid = "LetFlatRatePlanCheckEligibility"
    actions = [
      "cloudwatch:GetMetricData",
      "freetier:GetAccountPlanState",
      "shield:ListProtections",
    ]
    resources = ["*"]
  }

  statement {
    sid = "ChangeAppRolesOnlyWithBoundary"
    actions = [
      "iam:AttachRolePolicy",
      "iam:CreateRole",
      "iam:DeleteRolePolicy",
      "iam:DetachRolePolicy",
      "iam:PutRolePolicy",
    ]
    resources = [local.app_roles_arn]

    condition {
      test     = "ArnEquals"
      variable = "iam:PermissionsBoundary"
      values   = [aws_iam_policy.app_boundary.arn]
    }
  }

  statement {
    sid = "ManageAppRoles"
    actions = [
      "iam:DeleteRole",
      "iam:Get*",
      "iam:List*",
      "iam:TagRole",
      "iam:UntagRole",
      "iam:UpdateAssumeRolePolicy",
      "iam:UpdateRole",
    ]
    resources = [local.app_roles_arn]
  }

  statement {
    sid       = "PassAppRolesToLambda"
    actions   = ["iam:PassRole"]
    resources = [local.app_roles_arn]

    condition {
      test     = "StringEquals"
      variable = "iam:PassedToService"
      values   = ["lambda.amazonaws.com"]
    }
  }

  statement {
    sid       = "CreateServiceLinkedRoles"
    actions   = ["iam:CreateServiceLinkedRole"]
    resources = ["arn:aws:iam::${local.account_id}:role/aws-service-role/*"]
  }

  statement {
    sid       = "NeverRemoveBoundary"
    effect    = "Deny"
    actions   = ["iam:DeleteRolePermissionsBoundary"]
    resources = ["*"]
  }

  statement {
    sid    = "NeverStartPaidPlan"
    effect = "Deny"
    # UpdateSubscription も塞ぐ。上位のプランへの変更は即時に課金が始まり、承認を挟む仕組みが AWS の文書に無い。
    actions = [
      "pricingplanmanager:ApprovePaidSubscription",
      "pricingplanmanager:UpdateSubscription",
    ]
    resources = ["*"]
  }

  statement {
    sid         = "NeverChangeFoundation"
    effect      = "Deny"
    not_actions = ["iam:Get*", "iam:List*"]
    resources = [
      local.ci_roles_arn,
      aws_iam_openid_connect_provider.github.arn,
      aws_iam_policy.app_boundary.arn,
      "${aws_s3_bucket.tfstate.arn}/bootstrap/*",
    ]
  }
}

resource "aws_iam_role_policy" "ci_apply" {
  name   = "apply"
  role   = aws_iam_role.ci_apply.name
  policy = data.aws_iam_policy_document.ci_apply.json
}
