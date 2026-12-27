terraform {
  backend "s3" {
    bucket       = "nothing-tfstate-9d350262b2ad92a4c486ab8948"
    key          = "bootstrap/terraform.tfstate"
    region       = "ap-northeast-1"
    use_lockfile = true
  }
}
