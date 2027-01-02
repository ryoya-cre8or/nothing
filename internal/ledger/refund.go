package ledger

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

var ErrRefundChanged = errors.New("ledger: refund of the charge was changed by another writer")

// 返金 1 件ずつの額を引かない。Stripe が持つ「この支払いの返金の累計」との差を引く。累計どうしの差なら、同じ通知が 2 回届いても、届く順番が入れ替わっても、引く額は変わらない。
//
// refundedNow を、台帳を読む前に呼ばない。先に呼ぶと、並んで動くもう 1 つの処理が書いた新しい累計を、古い累計で上書きする。
func (l Ledger) SyncRefund(ctx context.Context, chargeID string, refundedNow func(context.Context) (int64, error)) (subtractedJPY int64, err error) {
	if chargeID == "" {
		return 0, errors.New("refund lacks the id of its charge")
	}

	recorded, exists, err := l.recordedRefund(ctx, chargeID)
	if err != nil {
		return 0, err
	}

	now, err := refundedNow(ctx)
	if err != nil {
		return 0, err
	}
	if now < 0 {
		return 0, fmt.Errorf("refunded amount is negative: %d", now)
	}
	if now == recorded {
		return 0, nil
	}

	unchanged := &types.Update{
		TableName:        aws.String(l.table),
		Key:              item("CHARGE#"+chargeID, "REFUND", nil),
		UpdateExpression: aws.String("SET refunded_jpy = :now"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":now": number(now),
		},
		ConditionExpression: aws.String(notRecordedYet),
	}
	if exists {
		unchanged.ConditionExpression = aws.String("refunded_jpy = :recorded")
		unchanged.ExpressionAttributeValues[":recorded"] = number(recorded)
	}

	_, err = l.db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: []types.TransactWriteItem{
			{Update: unchanged},
			{Update: &types.Update{
				TableName:                 aws.String(l.table),
				Key:                       item("TOTAL", "TOTAL", nil),
				UpdateExpression:          aws.String("ADD amount_jpy :change"),
				ExpressionAttributeValues: map[string]types.AttributeValue{":change": number(recorded - now)},
			}},
		},
	})
	if conditionFailed(err) {
		return 0, ErrRefundChanged
	}
	if err != nil {
		return 0, fmt.Errorf("record refund: %w", err)
	}
	return now - recorded, nil
}

func (l Ledger) recordedRefund(ctx context.Context, chargeID string) (refundedJPY int64, exists bool, err error) {
	out, err := l.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(l.table),
		Key:       item("CHARGE#"+chargeID, "REFUND", nil),
		// 結果整合の読み取りにしない。直前の書き込みが見えないと、古い累計をもとに書こうとして、条件で落ちる。
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return 0, false, fmt.Errorf("get recorded refund: %w", err)
	}
	if out.Item == nil {
		return 0, false, nil
	}

	recorded, ok := out.Item["refunded_jpy"].(*types.AttributeValueMemberN)
	if !ok {
		return 0, false, errors.New("refunded_jpy of the recorded refund is not a number")
	}
	refundedJPY, err = strconv.ParseInt(recorded.Value, 10, 64)
	return refundedJPY, true, err
}
