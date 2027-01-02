resource "aws_dynamodb_table" "main" {
  name      = "nothing-main"
  hash_key  = "pk"
  range_key = "sk"

  # PROVISIONED にしない。無料の 25 単位に収まる量だが、差は月に数円で、容量が足りずに書き込みが弾かれる心配を持ち込まない。
  billing_mode = "PAY_PER_REQUEST"

  deletion_protection_enabled = true

  attribute {
    name = "pk"
    type = "S"
  }

  attribute {
    name = "sk"
    type = "S"
  }

  ttl {
    attribute_name = "expires_at"
    enabled        = true
  }

  point_in_time_recovery {
    enabled = true
  }
}
