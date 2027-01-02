package ledger

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/ryoya-cre8or/nothing/internal/dynamotest"
)

type unwritable struct{}

func (unwritable) GetItem(context.Context, *dynamodb.GetItemInput, ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	return nil, errors.New("dynamodb is down")
}

func (unwritable) TransactWriteItems(context.Context, *dynamodb.TransactWriteItemsInput, ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
	return nil, errors.New("dynamodb is down")
}

func totalJPY(t *testing.T, db *dynamodb.Client, table string) int64 {
	t.Helper()
	total := dynamotest.GetItem(t, db, table, "TOTAL", "TOTAL")
	if total == nil {
		return 0
	}
	return dynamotest.Number(t, total, "amount_jpy")
}

func TestRecordPaidInvoice(t *testing.T) {
	ctx := context.Background()
	first := PaidInvoice{EventID: "evt_1", InvoiceID: "in_1", CustomerID: "cus_1", AmountJPY: 1000}

	t.Run("支払われた請求書を記録すると、累計がその額だけ増える", func(t *testing.T) {
		db, table := dynamotest.NewTable(t)
		l := New(db, table)

		counted, err := l.RecordPaidInvoice(ctx, first)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if !counted {
			t.Error("counted = false, want true")
		}
		if got := totalJPY(t, db, table); got != 1000 {
			t.Errorf("total = %d, want 1000", got)
		}
	})

	t.Run("別々の請求書を記録すると、累計は合計になる", func(t *testing.T) {
		db, table := dynamotest.NewTable(t)
		l := New(db, table)

		for _, paid := range []PaidInvoice{
			first,
			{EventID: "evt_2", InvoiceID: "in_2", CustomerID: "cus_2", AmountJPY: 100},
			{EventID: "evt_3", InvoiceID: "in_3", CustomerID: "cus_1", AmountJPY: 10000},
		} {
			if _, err := l.RecordPaidInvoice(ctx, paid); err != nil {
				t.Fatalf("err = %v", err)
			}
		}
		if got := totalJPY(t, db, table); got != 11100 {
			t.Errorf("total = %d, want 11100", got)
		}
	})

	t.Run("同じイベントが 2 回届いても、累計は 1 回分だけ増える", func(t *testing.T) {
		db, table := dynamotest.NewTable(t)
		l := New(db, table)
		if _, err := l.RecordPaidInvoice(ctx, first); err != nil {
			t.Fatalf("err = %v", err)
		}

		counted, err := l.RecordPaidInvoice(ctx, first)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if counted {
			t.Error("counted = true, want false")
		}
		if got := totalJPY(t, db, table); got != 1000 {
			t.Errorf("total = %d, want 1000", got)
		}
	})

	t.Run("同じ請求書が別のイベントとして届いても、累計は 1 回分だけ増える", func(t *testing.T) {
		db, table := dynamotest.NewTable(t)
		l := New(db, table)
		if _, err := l.RecordPaidInvoice(ctx, first); err != nil {
			t.Fatalf("err = %v", err)
		}

		again := first
		again.EventID = "evt_other"
		counted, err := l.RecordPaidInvoice(ctx, again)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if counted {
			t.Error("counted = true, want false")
		}
		if got := totalJPY(t, db, table); got != 1000 {
			t.Errorf("total = %d, want 1000", got)
		}
	})

	t.Run("同じ請求書が同時に届いても、累計は 1 回分だけ増える", func(t *testing.T) {
		db, table := dynamotest.NewTable(t)
		l := New(db, table)

		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				// 結果は見ない。競合で失敗した分は SQS が配り直すので、ここで確かめるのは累計だけ。
				_, _ = l.RecordPaidInvoice(ctx, first)
			})
		}
		wg.Wait()

		if _, err := l.RecordPaidInvoice(ctx, first); err != nil {
			t.Fatalf("err = %v", err)
		}
		if got := totalJPY(t, db, table); got != 1000 {
			t.Errorf("total = %d, want 1000", got)
		}
	})

	t.Run("0 円の請求書も記録し、累計は変えない", func(t *testing.T) {
		db, table := dynamotest.NewTable(t)
		l := New(db, table)

		free := first
		free.AmountJPY = 0
		counted, err := l.RecordPaidInvoice(ctx, free)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if !counted {
			t.Error("counted = false, want true")
		}
		if got := totalJPY(t, db, table); got != 0 {
			t.Errorf("total = %d, want 0", got)
		}
	})

	t.Run("請求書ごとに、額と顧客を残す", func(t *testing.T) {
		db, table := dynamotest.NewTable(t)
		if _, err := New(db, table).RecordPaidInvoice(ctx, first); err != nil {
			t.Fatalf("err = %v", err)
		}

		invoice := dynamotest.GetItem(t, db, table, "INVOICE#in_1", "INVOICE")
		if got := dynamotest.Number(t, invoice, "amount_jpy"); got != 1000 {
			t.Errorf("amount_jpy = %d, want 1000", got)
		}
		if got := dynamotest.String(t, invoice, "customer_id"); got != "cus_1" {
			t.Errorf("customer_id = %q, want cus_1", got)
		}
	})

	t.Run("処理したイベントの記録は、35 日後に消してよいと印を付ける", func(t *testing.T) {
		db, table := dynamotest.NewTable(t)
		l := New(db, table)
		now := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
		l.now = func() time.Time { return now }
		if _, err := l.RecordPaidInvoice(ctx, first); err != nil {
			t.Fatalf("err = %v", err)
		}

		event := dynamotest.GetItem(t, db, table, "EVENT#evt_1", "EVENT")
		if got, want := dynamotest.Number(t, event, "expires_at"), now.Add(35*24*time.Hour).Unix(); got != want {
			t.Errorf("expires_at = %d, want %d", got, want)
		}
	})

	t.Run("書き込めなかったときは、失敗を返す", func(t *testing.T) {
		counted, err := New(unwritable{}, "nothing-main").RecordPaidInvoice(ctx, first)
		if err == nil {
			t.Error("err = nil, want error")
		}
		if counted {
			t.Error("counted = true, want false")
		}
	})

	for name, broken := range map[string]PaidInvoice{
		"イベントの ID が無い請求書は記録しない": {InvoiceID: "in_1", CustomerID: "cus_1", AmountJPY: 1000},
		"請求書の ID が無い請求書は記録しない":  {EventID: "evt_1", CustomerID: "cus_1", AmountJPY: 1000},
		"顧客の ID が無い請求書は記録しない":   {EventID: "evt_1", InvoiceID: "in_1", AmountJPY: 1000},
		"額が負の請求書は記録しない":         {EventID: "evt_1", InvoiceID: "in_1", CustomerID: "cus_1", AmountJPY: -1},
	} {
		t.Run(name, func(t *testing.T) {
			db, table := dynamotest.NewTable(t)

			if _, err := New(db, table).RecordPaidInvoice(ctx, broken); err == nil {
				t.Error("err = nil, want error")
			}
			if got := totalJPY(t, db, table); got != 0 {
				t.Errorf("total = %d, want 0", got)
			}
		})
	}
}
