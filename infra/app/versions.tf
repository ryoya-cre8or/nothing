terraform {
  required_version = "1.17.3"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.75.0"
    }
  }
}

provider "aws" {
  region              = "ap-northeast-1"
  allowed_account_ids = [var.aws_account_id]

  default_tags {
    tags = {
      Project   = "nothing"
      ManagedBy = "terraform"
    }
  }
}
