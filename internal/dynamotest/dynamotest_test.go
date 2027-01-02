package dynamotest

import (
	"context"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func TestNewTable(t *testing.T) {
	t.Run("作ったテーブルに書いた項目を、そのまま読める", func(t *testing.T) {
		db, table := NewTable(t)
		if _, err := db.PutItem(context.Background(), &dynamodb.PutItemInput{
			TableName: aws.String(table),
			Item: map[string]types.AttributeValue{
				"pk":         &types.AttributeValueMemberS{Value: "TOTAL"},
				"sk":         &types.AttributeValueMemberS{Value: "TOTAL"},
				"amount_jpy": &types.AttributeValueMemberN{Value: "1100"},
				"note":       &types.AttributeValueMemberS{Value: "nothing"},
			},
		}); err != nil {
			t.Fatalf("put: %v", err)
		}

		item := GetItem(t, db, table, "TOTAL", "TOTAL")
		if got := Number(t, item, "amount_jpy"); got != 1100 {
			t.Errorf("amount_jpy = %d, want 1100", got)
		}
		if got := String(t, item, "note"); got != "nothing" {
			t.Errorf("note = %q, want nothing", got)
		}
	})

	t.Run("テーブルはテストごとに別で、ほかのテストが書いた項目は見えない", func(t *testing.T) {
		db, table := NewTable(t)

		if item := GetItem(t, db, table, "TOTAL", "TOTAL"); item != nil {
			t.Errorf("item = %v, want nil", item)
		}
	})
}
