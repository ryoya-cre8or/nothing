package stripeevents

import (
	"context"
	"errors"
	"testing"

	"github.com/ryoya-cre8or/nothing/internal/ledger"
)

const invoicePaidNotification = `{
	"id": "evt_1",
	"object": "v2.core.event",
	"type": "v1.invoice.paid",
	"livemode": false,
	"created": "2027-01-02T03:04:05.000Z",
	"related_object": {"id": "in_1", "type": "invoice", "url": "/v1/invoices/in_1"}
}`

type stripeInvoices struct {
	invoice Invoice
	err     error
	readIDs []string
}

func (s *stripeInvoices) Invoice(_ context.Context, id string) (Invoice, error) {
	s.readIDs = append(s.readIDs, id)
	return s.invoice, s.err
}

const chargeRefundedNotification = `{
	"id": "evt_5",
	"object": "v2.core.event",
	"type": "v1.charge.refunded",
	"related_object": {"id": "ch_1", "type": "charge", "url": "/v1/charges/ch_1"}
}`

type stripeCharges struct {
	charge  Charge
	err     error
	readIDs []string
}

func (s *stripeCharges) Charge(_ context.Context, id string) (Charge, error) {
	s.readIDs = append(s.readIDs, id)
	return s.charge, s.err
}

type syncedRefund struct {
	chargeID    string
	refundedJPY int64
}

type recorder struct {
	alreadyCounted bool
	err            error
	recorded       []ledger.PaidInvoice
	refunds        []syncedRefund
}

func (r *recorder) SyncRefund(ctx context.Context, chargeID string, refundedNow func(context.Context) (int64, error)) (int64, error) {
	if r.err != nil {
		return 0, r.err
	}
	now, err := refundedNow(ctx)
	if err != nil {
		return 0, err
	}
	r.refunds = append(r.refunds, syncedRefund{chargeID: chargeID, refundedJPY: now})
	return now, nil
}

func (r *recorder) RecordPaidInvoice(_ context.Context, paid ledger.PaidInvoice) (bool, error) {
	if r.err != nil {
		return false, r.err
	}
	r.recorded = append(r.recorded, paid)
	return !r.alreadyCounted, nil
}

func paidInJPY() Invoice {
	return Invoice{ID: "in_1", CustomerID: "cus_1", Currency: "jpy", AmountPaid: 1000, Paid: true}
}

func TestHandle(t *testing.T) {
	ctx := context.Background()

	t.Run("請求書が支払われた通知が届くと、Stripe から取った額を台帳に記録する", func(t *testing.T) {
		invoices, rec := &stripeInvoices{invoice: paidInJPY()}, &recorder{}

		if err := (Handler{Invoices: invoices, Ledger: rec}).Handle(ctx, []byte(invoicePaidNotification)); err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(invoices.readIDs) != 1 || invoices.readIDs[0] != "in_1" {
			t.Errorf("read invoices %v, want [in_1]", invoices.readIDs)
		}
		want := ledger.PaidInvoice{EventID: "evt_1", InvoiceID: "in_1", CustomerID: "cus_1", AmountJPY: 1000}
		if len(rec.recorded) != 1 || rec.recorded[0] != want {
			t.Errorf("recorded %+v, want [%+v]", rec.recorded, want)
		}
	})

	t.Run("すでに数えた請求書の通知は、成功として終える", func(t *testing.T) {
		h := Handler{Invoices: &stripeInvoices{invoice: paidInJPY()}, Ledger: &recorder{alreadyCounted: true}}

		if err := h.Handle(ctx, []byte(invoicePaidNotification)); err != nil {
			t.Errorf("err = %v", err)
		}
	})

	refused := map[string]Invoice{
		"円でない請求書は、換算せずに失敗にする":       {ID: "in_1", CustomerID: "cus_1", Currency: "usd", AmountPaid: 1000, Paid: true},
		"取ってみたら支払い済みでなかった請求書は、数えない": {ID: "in_1", CustomerID: "cus_1", Currency: "jpy", AmountPaid: 0, Paid: false},
	}
	for name, invoice := range refused {
		t.Run(name, func(t *testing.T) {
			rec := &recorder{}

			if err := (Handler{Invoices: &stripeInvoices{invoice: invoice}, Ledger: rec}).Handle(ctx, []byte(invoicePaidNotification)); err == nil {
				t.Error("err = nil, want error")
			}
			if len(rec.recorded) != 0 {
				t.Errorf("recorded %+v, want nothing", rec.recorded)
			}
		})
	}

	t.Run("Stripe から請求書を取れないときは、失敗を返して配り直しに任せる", func(t *testing.T) {
		rec := &recorder{}
		h := Handler{Invoices: &stripeInvoices{err: errors.New("stripe is down")}, Ledger: rec}

		if err := h.Handle(ctx, []byte(invoicePaidNotification)); err == nil {
			t.Error("err = nil, want error")
		}
		if len(rec.recorded) != 0 {
			t.Errorf("recorded %+v, want nothing", rec.recorded)
		}
	})

	t.Run("台帳に書けないときは、失敗を返して配り直しに任せる", func(t *testing.T) {
		h := Handler{Invoices: &stripeInvoices{invoice: paidInJPY()}, Ledger: &recorder{err: errors.New("dynamodb is down")}}

		if err := h.Handle(ctx, []byte(invoicePaidNotification)); err == nil {
			t.Error("err = nil, want error")
		}
	})

	t.Run("知らない種別の通知は、Stripe にも台帳にも触れずに成功として捨てる", func(t *testing.T) {
		invoices, rec := &stripeInvoices{invoice: paidInJPY()}, &recorder{}
		body := `{"id":"evt_2","object":"v2.core.event","type":"v1.customer.created","related_object":{"id":"cus_1"}}`

		if err := (Handler{Invoices: invoices, Ledger: rec}).Handle(ctx, []byte(body)); err != nil {
			t.Errorf("err = %v", err)
		}
		if len(invoices.readIDs) != 0 || len(rec.recorded) != 0 {
			t.Errorf("read %v and recorded %+v, want nothing", invoices.readIDs, rec.recorded)
		}
	})

	broken := map[string]string{
		"snapshot events が届いたら、捨てずに失敗にする": `{"id":"evt_3","object":"event","type":"invoice.paid","data":{"object":{"id":"in_1","amount_paid":1000}}}`,
		"JSON として読めない本文は、失敗にする":           `not json`,
		"イベントの ID が無い通知は、失敗にする":           `{"object":"v2.core.event","type":"v1.invoice.paid","related_object":{"id":"in_1"}}`,
		"請求書の ID が無い通知は、失敗にする":            `{"id":"evt_4","object":"v2.core.event","type":"v1.invoice.paid"}`,
	}
	for name, body := range broken {
		t.Run(name, func(t *testing.T) {
			invoices, rec := &stripeInvoices{invoice: paidInJPY()}, &recorder{}

			if err := (Handler{Invoices: invoices, Ledger: rec}).Handle(ctx, []byte(body)); err == nil {
				t.Error("err = nil, want error")
			}
			if len(invoices.readIDs) != 0 || len(rec.recorded) != 0 {
				t.Errorf("read %v and recorded %+v, want nothing", invoices.readIDs, rec.recorded)
			}
		})
	}
}

func TestHandleChargeRefunded(t *testing.T) {
	ctx := context.Background()
	refundedInJPY := Charge{ID: "ch_1", Currency: "jpy", AmountRefunded: 300}

	t.Run("支払いが返金された通知が届くと、Stripe から取った返金の累計を台帳に渡す", func(t *testing.T) {
		charges, rec := &stripeCharges{charge: refundedInJPY}, &recorder{}

		if err := (Handler{Charges: charges, Ledger: rec}).Handle(ctx, []byte(chargeRefundedNotification)); err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(charges.readIDs) != 1 || charges.readIDs[0] != "ch_1" {
			t.Errorf("read charges %v, want [ch_1]", charges.readIDs)
		}
		want := syncedRefund{chargeID: "ch_1", refundedJPY: 300}
		if len(rec.refunds) != 1 || rec.refunds[0] != want {
			t.Errorf("synced %+v, want [%+v]", rec.refunds, want)
		}
	})

	t.Run("円でない支払いの返金は、換算せずに失敗にする", func(t *testing.T) {
		rec := &recorder{}
		h := Handler{Charges: &stripeCharges{charge: Charge{ID: "ch_1", Currency: "usd", AmountRefunded: 300}}, Ledger: rec}

		if err := h.Handle(ctx, []byte(chargeRefundedNotification)); err == nil {
			t.Error("err = nil, want error")
		}
		if len(rec.refunds) != 0 {
			t.Errorf("synced %+v, want nothing", rec.refunds)
		}
	})

	t.Run("Stripe から支払いを取れないときは、失敗を返して配り直しに任せる", func(t *testing.T) {
		rec := &recorder{}
		h := Handler{Charges: &stripeCharges{err: errors.New("stripe is down")}, Ledger: rec}

		if err := h.Handle(ctx, []byte(chargeRefundedNotification)); err == nil {
			t.Error("err = nil, want error")
		}
		if len(rec.refunds) != 0 {
			t.Errorf("synced %+v, want nothing", rec.refunds)
		}
	})

	t.Run("台帳がほかの処理と競合して書けなかったときは、失敗を返して配り直しに任せる", func(t *testing.T) {
		h := Handler{Charges: &stripeCharges{charge: refundedInJPY}, Ledger: &recorder{err: ledger.ErrRefundChanged}}

		if err := h.Handle(ctx, []byte(chargeRefundedNotification)); !errors.Is(err, ledger.ErrRefundChanged) {
			t.Errorf("err = %v, want ErrRefundChanged", err)
		}
	})

	t.Run("支払いの ID が無い通知は、失敗にする", func(t *testing.T) {
		charges, rec := &stripeCharges{charge: refundedInJPY}, &recorder{}
		body := `{"id":"evt_6","object":"v2.core.event","type":"v1.charge.refunded"}`

		if err := (Handler{Charges: charges, Ledger: rec}).Handle(ctx, []byte(body)); err == nil {
			t.Error("err = nil, want error")
		}
		if len(charges.readIDs) != 0 || len(rec.refunds) != 0 {
			t.Errorf("read %v and synced %+v, want nothing", charges.readIDs, rec.refunds)
		}
	})
}
