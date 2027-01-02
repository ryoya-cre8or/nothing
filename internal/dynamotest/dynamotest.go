package dynamotest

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

const endpointEnv = "DYNAMODB_LOCAL_ENDPOINT"

// 差し替えた偽物の DynamoDB で済ませない。条件式の書き間違いは、式を実際に評価させないと見つからない。
func NewTable(t *testing.T) (*dynamodb.Client, string) {
	t.Helper()
	ctx := context.Background()

	endpoint := os.Getenv(endpointEnv)
	if endpoint == "" {
		// CI では飛ばさない。飛ばすと、DynamoDB に書く仕様を 1 つも確かめないまま緑になる。
		if os.Getenv("CI") != "" {
			t.Fatalf("%s is not set", endpointEnv)
		}
		t.Skipf("%s is not set. `make test-with-db` starts DynamoDB Local and sets it", endpointEnv)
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

func GetItem(t *testing.T, db *dynamodb.Client, table, pk, sk string) map[string]types.AttributeValue {
	t.Helper()
	out, err := db.GetItem(context.Background(), &dynamodb.GetItemInput{
		TableName: aws.String(table),
		Key: map[string]types.AttributeValue{
			"pk": &types.AttributeValueMemberS{Value: pk},
			"sk": &types.AttributeValueMemberS{Value: sk},
		},
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		t.Fatalf("get %s/%s: %v", pk, sk, err)
	}
	return out.Item
}

func Number(t *testing.T, item map[string]types.AttributeValue, attribute string) int64 {
	t.Helper()
	n, ok := item[attribute].(*types.AttributeValueMemberN)
	if !ok {
		t.Fatalf("%s = %v, want a number", attribute, item[attribute])
	}
	value, err := strconv.ParseInt(n.Value, 10, 64)
	if err != nil {
		t.Fatalf("%s = %q: %v", attribute, n.Value, err)
	}
	return value
}

func String(t *testing.T, item map[string]types.AttributeValue, attribute string) string {
	t.Helper()
	s, ok := item[attribute].(*types.AttributeValueMemberS)
	if !ok {
		t.Fatalf("%s = %v, want a string", attribute, item[attribute])
	}
	return s.Value
}
