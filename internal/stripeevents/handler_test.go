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

type recorder struct {
	alreadyCounted bool
	err            error
	recorded       []ledger.PaidInvoice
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
