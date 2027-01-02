package ledger

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// 30 日より短くしない。Stripe は、ダッシュボードや CLI からの送り直しを 30 日まで受け付ける。
const eventRetention = 35 * 24 * time.Hour

const notRecordedYet = "attribute_not_exists(pk)"

type DB interface {
	GetItem(ctx context.Context, in *dynamodb.GetItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	TransactWriteItems(ctx context.Context, in *dynamodb.TransactWriteItemsInput, opts ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error)
}

type Ledger struct {
	db    DB
	table string
	now   func() time.Time
}

func New(db DB, table string) Ledger {
	return Ledger{db: db, table: table, now: time.Now}
}

type PaidInvoice struct {
	EventID    string
	InvoiceID  string
	CustomerID string
	AmountJPY  int64
}

func (l Ledger) RecordPaidInvoice(ctx context.Context, paid PaidInvoice) (counted bool, err error) {
	if paid.EventID == "" || paid.InvoiceID == "" || paid.CustomerID == "" {
		return false, errors.New("paid invoice lacks an id")
	}
	if paid.AmountJPY < 0 {
		return false, fmt.Errorf("paid amount is negative: %d", paid.AmountJPY)
	}

	// イベントの ID だけで二重を防がない。Stripe は、同じ請求書について別々のイベントを 2 つ作ることがある。
	// 3 つを別々に書かない。途中で失敗すると、請求書は記録済みなのに累計が増えていない、という状態が残る。
	_, err = l.db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: []types.TransactWriteItem{
			{Put: &types.Put{
				TableName: aws.String(l.table),
				Item: item("EVENT#"+paid.EventID, "EVENT", map[string]types.AttributeValue{
					"type":       &types.AttributeValueMemberS{Value: "v1.invoice.paid"},
					"expires_at": number(l.now().Add(eventRetention).Unix()),
				}),
				ConditionExpression: aws.String(notRecordedYet),
			}},
			{Put: &types.Put{
				TableName: aws.String(l.table),
				Item: item("INVOICE#"+paid.InvoiceID, "INVOICE", map[string]types.AttributeValue{
					"amount_jpy":  number(paid.AmountJPY),
					"customer_id": &types.AttributeValueMemberS{Value: paid.CustomerID},
				}),
				ConditionExpression: aws.String(notRecordedYet),
			}},
			{Update: &types.Update{
				TableName:                 aws.String(l.table),
				Key:                       item("TOTAL", "TOTAL", nil),
				UpdateExpression:          aws.String("ADD amount_jpy :paid"),
				ExpressionAttributeValues: map[string]types.AttributeValue{":paid": number(paid.AmountJPY)},
			}},
		},
	})
	if conditionFailed(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("record paid invoice: %w", err)
	}
	return true, nil
}

func conditionFailed(err error) bool {
	var canceled *types.TransactionCanceledException
	if !errors.As(err, &canceled) {
		return false
	}
	for _, reason := range canceled.CancellationReasons {
		if aws.ToString(reason.Code) == "ConditionalCheckFailed" {
			return true
		}
	}
	return false
}

func item(pk, sk string, attributes map[string]types.AttributeValue) map[string]types.AttributeValue {
	it := map[string]types.AttributeValue{
		"pk": &types.AttributeValueMemberS{Value: pk},
		"sk": &types.AttributeValueMemberS{Value: sk},
	}
	for name, value := range attributes {
		it[name] = value
	}
	return it
}

func number(n int64) *types.AttributeValueMemberN {
	return &types.AttributeValueMemberN{Value: strconv.FormatInt(n, 10)}
}
