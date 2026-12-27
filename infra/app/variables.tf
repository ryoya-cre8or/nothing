variable "aws_account_id" {
  description = "リソースを作ってよい AWS アカウントの番号。別のアカウントにつながっていたら止める。"
  type        = string
  sensitive   = true

  validation {
    condition     = can(regex("^[0-9]{12}$", var.aws_account_id))
    error_message = "aws_account_id は 12桁の数字で指定する。"
  }
}
