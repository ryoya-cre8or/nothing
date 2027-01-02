package main

import (
	"context"
	"fmt"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

const (
	totalKeyValue = "TOTAL"
	attrAmountJPY = "amount_jpy"
)

type itemGetter interface {
	GetItem(ctx context.Context, in *dynamodb.GetItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
}

type tableTotal struct {
	db    itemGetter
	table string
}

func (t tableTotal) TotalAmountJPY(ctx context.Context) (int64, error) {
	out, err := t.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(t.table),
		Key: map[string]types.AttributeValue{
			"pk": &types.AttributeValueMemberS{Value: totalKeyValue},
			"sk": &types.AttributeValueMemberS{Value: totalKeyValue},
		},
	})
	if err != nil {
		return 0, fmt.Errorf("get total: %w", err)
	}
	if out.Item == nil {
		return 0, nil
	}

	amount, ok := out.Item[attrAmountJPY].(*types.AttributeValueMemberN)
	if !ok {
		return 0, fmt.Errorf("%s of total is not a number", attrAmountJPY)
	}
	return strconv.ParseInt(amount.Value, 10, 64)
}
