package ledger

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

const localEndpointEnv = "DYNAMODB_LOCAL_ENDPOINT"

// 偽物の DynamoDB で済ませない。条件式の書き間違いは、式を実際に評価させないと見つからない。
func newTestTable(t *testing.T) (*dynamodb.Client, string) {
	t.Helper()
	ctx := context.Background()

	endpoint := os.Getenv(localEndpointEnv)
	if endpoint == "" {
		// CI では飛ばさない。飛ばすと、台帳の仕様を 1 つも確かめないまま緑になる。
		if os.Getenv("CI") != "" {
			t.Fatalf("%s is not set", localEndpointEnv)
		}
		t.Skipf("%s is not set. `make test-with-db` starts DynamoDB Local and sets it", localEndpointEnv)
	}

	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion("ap-northeast-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("local", "local", "")),
	)
	if err != nil {
		t.Fatalf("load aws config: %v", err)
	}
	db := dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	})

	table := fmt.Sprintf("nothing-test-%d", time.Now().UnixNano())
	if _, err := db.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName:   aws.String(table),
		BillingMode: types.BillingModePayPerRequest,
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: aws.String("sk"), AttributeType: types.ScalarAttributeTypeS},
		},
		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: types.KeyTypeHash},
			{AttributeName: aws.String("sk"), KeyType: types.KeyTypeRange},
		},
	}); err != nil {
		t.Fatalf("create table: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.DeleteTable(ctx, &dynamodb.DeleteTableInput{TableName: aws.String(table)}); err != nil {
			t.Errorf("delete table: %v", err)
		}
	})
	return db, table
}

func getItem(t *testing.T, db *dynamodb.Client, table, pk, sk string) map[string]types.AttributeValue {
	t.Helper()
	out, err := db.GetItem(context.Background(), &dynamodb.GetItemInput{
		TableName:      aws.String(table),
		Key:            item(pk, sk, nil),
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		t.Fatalf("get %s/%s: %v", pk, sk, err)
	}
	return out.Item
}

func numberOf(t *testing.T, it map[string]types.AttributeValue, attribute string) int64 {
	t.Helper()
	n, ok := it[attribute].(*types.AttributeValueMemberN)
	if !ok {
		t.Fatalf("%s = %v, want a number", attribute, it[attribute])
	}
	value, err := strconv.ParseInt(n.Value, 10, 64)
	if err != nil {
		t.Fatalf("%s = %q: %v", attribute, n.Value, err)
	}
	return value
}

func stringOf(t *testing.T, it map[string]types.AttributeValue, attribute string) string {
	t.Helper()
	s, ok := it[attribute].(*types.AttributeValueMemberS)
	if !ok {
		t.Fatalf("%s = %v, want a string", attribute, it[attribute])
	}
	return s.Value
}

func totalJPY(t *testing.T, db *dynamodb.Client, table string) int64 {
	t.Helper()
	total := getItem(t, db, table, "TOTAL", "TOTAL")
	if total == nil {
		return 0
	}
	return numberOf(t, total, "amount_jpy")
}
