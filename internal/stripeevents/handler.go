package stripeevents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"github.com/ryoya-cre8or/nothing/internal/ledger"
)

const (
	typeInvoicePaid     = "v1.invoice.paid"
	typeChargeRefunded  = "v1.charge.refunded"
	objectSnapshotEvent = "event"
	currencyJPY         = "jpy"
)

type Invoice struct {
	ID         string
	CustomerID string
	Currency   string
	AmountPaid int64
	Paid       bool
}

type InvoiceReader interface {
	Invoice(ctx context.Context, id string) (Invoice, error)
}

type Charge struct {
	ID             string
	Currency       string
	AmountRefunded int64
}

type ChargeReader interface {
	Charge(ctx context.Context, id string) (Charge, error)
}

type Ledger interface {
	RecordPaidInvoice(ctx context.Context, paid ledger.PaidInvoice) (counted bool, err error)
	SyncRefund(ctx context.Context, chargeID string, refundedNow func(context.Context) (int64, error)) (subtractedJPY int64, err error)
}

type Handler struct {
	Invoices InvoiceReader
	Charges  ChargeReader
	Ledger   Ledger
}

type notification struct {
	ID            string `json:"id"`
	Object        string `json:"object"`
	Type          string `json:"type"`
	RelatedObject *struct {
		ID string `json:"id"`
	} `json:"related_object"`
}

// 署名を確かめ直さない。キューに入れられるのは、署名を確かめた受信用の Lambda だけ。
func (h Handler) Handle(ctx context.Context, body []byte) error {
	var n notification
	if err := json.Unmarshal(body, &n); err != nil {
		return fmt.Errorf("parse notification: %w", err)
	}
	if n.ID == "" {
		return errors.New("notification lacks an event id")
	}
	// snapshot events を「知らない種別」として捨てない。宛先を snapshot で登録した設定違いなので、失敗にして DLQ で気づけるようにする。
	if n.Object == objectSnapshotEvent {
		return fmt.Errorf("event %s is a snapshot event. the destination must send thin events", n.ID)
	}

	switch n.Type {
	case typeInvoicePaid:
		return h.invoicePaid(ctx, n)
	case typeChargeRefunded:
		return h.chargeRefunded(ctx, n)
	default:
		// 知らない種別を失敗にしない。失敗にすると配り直しのあと DLQ にたまり、本当の失敗が埋もれる。
		log.Printf("ignored: event=%s type=%s", n.ID, n.Type)
		return nil
	}
}

func (h Handler) invoicePaid(ctx context.Context, n notification) error {
	if n.RelatedObject == nil || n.RelatedObject.ID == "" {
		return fmt.Errorf("event %s lacks the id of its invoice", n.ID)
	}

	invoice, err := h.Invoices.Invoice(ctx, n.RelatedObject.ID)
	if err != nil {
		return fmt.Errorf("read invoice %s: %w", n.RelatedObject.ID, err)
	}
	if !invoice.Paid {
		return fmt.Errorf("invoice %s is not paid", invoice.ID)
	}
	// 円に換算して足さない。換算の率は日ごとに変わり、返金のときに同じ額を引けなくなる。
	if invoice.Currency != currencyJPY {
		return fmt.Errorf("invoice %s is in %q, not in jpy", invoice.ID, invoice.Currency)
	}

	counted, err := h.Ledger.RecordPaidInvoice(ctx, ledger.PaidInvoice{
		EventID:    n.ID,
		InvoiceID:  invoice.ID,
		CustomerID: invoice.CustomerID,
		AmountJPY:  invoice.AmountPaid,
	})
	if err != nil {
		return err
	}
	log.Printf("invoice paid: event=%s invoice=%s counted=%t", n.ID, invoice.ID, counted)
	return nil
}

func (h Handler) chargeRefunded(ctx context.Context, n notification) error {
	if n.RelatedObject == nil || n.RelatedObject.ID == "" {
		return fmt.Errorf("event %s lacks the id of its charge", n.ID)
	}
	chargeID := n.RelatedObject.ID

	subtracted, err := h.Ledger.SyncRefund(ctx, chargeID, func(ctx context.Context) (int64, error) {
		charge, err := h.Charges.Charge(ctx, chargeID)
		if err != nil {
			return 0, fmt.Errorf("read charge %s: %w", chargeID, err)
		}
		if charge.Currency != currencyJPY {
			return 0, fmt.Errorf("charge %s is in %q, not in jpy", charge.ID, charge.Currency)
		}
		return charge.AmountRefunded, nil
	})
	if err != nil {
		return err
	}
	log.Printf("charge refunded: event=%s charge=%s subtracted=%d", n.ID, chargeID, subtracted)
	return nil
}
