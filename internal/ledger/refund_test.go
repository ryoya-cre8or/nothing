package ledger

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/ryoya-cre8or/nothing/internal/dynamotest"
)

func refunded(amountJPY int64) func(context.Context) (int64, error) {
	return func(context.Context) (int64, error) { return amountJPY, nil }
}

func ledgerWithPaid1000(t *testing.T) (Ledger, *dynamodb.Client, string) {
	t.Helper()
	db, table := dynamotest.NewTable(t)
	l := New(db, table)
	if _, err := l.RecordPaidInvoice(context.Background(), PaidInvoice{EventID: "evt_1", InvoiceID: "in_1", CustomerID: "cus_1", AmountJPY: 1000}); err != nil {
		t.Fatalf("record paid invoice: %v", err)
	}
	return l, db, table
}

func TestSyncRefund(t *testing.T) {
	ctx := context.Background()

	t.Run("返金されると、累計が返金の額だけ減る", func(t *testing.T) {
		l, db, table := ledgerWithPaid1000(t)

		subtracted, err := l.SyncRefund(ctx, "ch_1", refunded(300))
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if subtracted != 300 {
			t.Errorf("subtracted = %d, want 300", subtracted)
		}
		if got := totalJPY(t, db, table); got != 700 {
			t.Errorf("total = %d, want 700", got)
		}
	})

	t.Run("同じ返金の通知が 2 回届いても、累計は 1 回分だけ減る", func(t *testing.T) {
		l, db, table := ledgerWithPaid1000(t)
		if _, err := l.SyncRefund(ctx, "ch_1", refunded(300)); err != nil {
			t.Fatalf("err = %v", err)
		}

		subtracted, err := l.SyncRefund(ctx, "ch_1", refunded(300))
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if subtracted != 0 {
			t.Errorf("subtracted = %d, want 0", subtracted)
		}
		if got := totalJPY(t, db, table); got != 700 {
			t.Errorf("total = %d, want 700", got)
		}
	})

	t.Run("同じ支払いが 2 回に分けて返金されると、Stripe の累計との差だけ減る", func(t *testing.T) {
		l, db, table := ledgerWithPaid1000(t)
		if _, err := l.SyncRefund(ctx, "ch_1", refunded(300)); err != nil {
			t.Fatalf("err = %v", err)
		}

		subtracted, err := l.SyncRefund(ctx, "ch_1", refunded(1000))
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if subtracted != 700 {
			t.Errorf("subtracted = %d, want 700", subtracted)
		}
		if got := totalJPY(t, db, table); got != 0 {
			t.Errorf("total = %d, want 0", got)
		}
	})

	t.Run("別々の支払いの返金は、それぞれ減る", func(t *testing.T) {
		l, db, table := ledgerWithPaid1000(t)
		for _, chargeID := range []string{"ch_1", "ch_2"} {
			if _, err := l.SyncRefund(ctx, chargeID, refunded(100)); err != nil {
				t.Fatalf("err = %v", err)
			}
		}

		if got := totalJPY(t, db, table); got != 800 {
			t.Errorf("total = %d, want 800", got)
		}
	})

	t.Run("Stripe の累計が減っていたら、その分を累計に戻す", func(t *testing.T) {
		l, db, table := ledgerWithPaid1000(t)
		if _, err := l.SyncRefund(ctx, "ch_1", refunded(1000)); err != nil {
			t.Fatalf("err = %v", err)
		}

		subtracted, err := l.SyncRefund(ctx, "ch_1", refunded(300))
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if subtracted != -700 {
			t.Errorf("subtracted = %d, want -700", subtracted)
		}
		if got := totalJPY(t, db, table); got != 700 {
			t.Errorf("total = %d, want 700", got)
		}
	})

	t.Run("古い累計を読んでいる間にほかの処理が新しい累計を書いたら、古い累計では書かない", func(t *testing.T) {
		l, db, table := ledgerWithPaid1000(t)

		staleRead := func(ctx context.Context) (int64, error) {
			if _, err := l.SyncRefund(ctx, "ch_1", refunded(1000)); err != nil {
				t.Fatalf("the other writer: %v", err)
			}
			return 300, nil
		}
		if _, err := l.SyncRefund(ctx, "ch_1", staleRead); !errors.Is(err, ErrRefundChanged) {
			t.Fatalf("err = %v, want ErrRefundChanged", err)
		}
		if got := totalJPY(t, db, table); got != 0 {
			t.Errorf("total = %d, want 0", got)
		}
	})

	t.Run("Stripe の累計を読めないときは、何も書かずに失敗を返す", func(t *testing.T) {
		l, db, table := ledgerWithPaid1000(t)
		stripeDown := func(context.Context) (int64, error) { return 0, errors.New("stripe is down") }

		if _, err := l.SyncRefund(ctx, "ch_1", stripeDown); err == nil {
			t.Error("err = nil, want error")
		}
		if got := totalJPY(t, db, table); got != 1000 {
			t.Errorf("total = %d, want 1000", got)
		}
	})

	t.Run("累計が負の返金は記録しない", func(t *testing.T) {
		l, db, table := ledgerWithPaid1000(t)

		if _, err := l.SyncRefund(ctx, "ch_1", refunded(-1)); err == nil {
			t.Error("err = nil, want error")
		}
		if got := totalJPY(t, db, table); got != 1000 {
			t.Errorf("total = %d, want 1000", got)
		}
	})

	t.Run("支払いの ID が無い返金は、Stripe も読まずに失敗にする", func(t *testing.T) {
		l, _, _ := ledgerWithPaid1000(t)
		read := false

		_, err := l.SyncRefund(ctx, "", func(context.Context) (int64, error) { read = true; return 300, nil })
		if err == nil {
			t.Error("err = nil, want error")
		}
		if read {
			t.Error("read the refunded amount, want not to")
		}
	})

	t.Run("台帳を読めないときは、Stripe も読まずに失敗を返す", func(t *testing.T) {
		read := false

		_, err := New(unwritable{}, "nothing-main").SyncRefund(ctx, "ch_1", func(context.Context) (int64, error) { read = true; return 300, nil })
		if err == nil {
			t.Error("err = nil, want error")
		}
		if read {
			t.Error("read the refunded amount, want not to")
		}
	})
}
