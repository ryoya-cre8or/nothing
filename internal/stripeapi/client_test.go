package stripeapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/stripe/stripe-go/v87"

	"github.com/ryoya-cre8or/nothing/internal/stripeevents"
)

const (
	keyParameter = "/nothing/stripe/api-key"
	testAPIKey   = "rk_test_not_a_real_key"

	paidInvoice    = `{"id":"in_1","object":"invoice","status":"paid","currency":"jpy","amount_paid":1000,"customer":"cus_1"}`
	openInvoice    = `{"id":"in_1","object":"invoice","status":"open","currency":"jpy","amount_paid":0,"customer":"cus_1"}`
	refundedCharge = `{"id":"ch_1","object":"charge","currency":"jpy","amount":1000,"amount_refunded":300,"refunded":false}`
	stripeError    = `{"error":{"type":"invalid_request_error","message":"No such invoice"}}`
)

type parameterStore struct {
	value string
	err   error
	reads []string
}

func (s *parameterStore) GetParameter(_ context.Context, params *ssm.GetParameterInput, _ ...func(*ssm.Options)) (*ssm.GetParameterOutput, error) {
	s.reads = append(s.reads, aws.ToString(params.Name))
	if s.err != nil {
		return nil, s.err
	}
	return &ssm.GetParameterOutput{Parameter: &types.Parameter{Value: aws.String(s.value)}}, nil
}

type fakeStripe struct {
	status   int
	body     string
	requests []string
	keys     []string
}

func (f *fakeStripe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	f.keys = append(f.keys, r.Header.Get("Authorization"))
	w.WriteHeader(f.status)
	_, _ = w.Write([]byte(f.body))
}

func clientAgainst(t *testing.T, f *fakeStripe, store *parameterStore) *Client {
	t.Helper()
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)

	backends := stripe.NewBackendsWithConfig(&stripe.BackendConfig{
		URL:               stripe.String(server.URL),
		MaxNetworkRetries: stripe.Int64(0),
		LeveledLogger:     &stripe.LeveledLogger{Level: stripe.LevelNull},
	})
	c := NewClient(store, keyParameter)
	c.connect = func(apiKey string) *stripe.Client { return stripe.NewClient(apiKey, stripe.WithBackends(backends)) }
	return c
}

func TestInvoice(t *testing.T) {
	ctx := context.Background()

	t.Run("Stripe の請求書から、額と通貨と顧客と、支払い済みかどうかを読む", func(t *testing.T) {
		f := &fakeStripe{status: http.StatusOK, body: paidInvoice}
		c := clientAgainst(t, f, &parameterStore{value: testAPIKey})

		got, err := c.Invoice(ctx, "in_1")
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		want := stripeevents.Invoice{ID: "in_1", CustomerID: "cus_1", Currency: "jpy", AmountPaid: 1000, Paid: true}
		if got != want {
			t.Errorf("invoice = %+v, want %+v", got, want)
		}
		if len(f.requests) != 1 || f.requests[0] != "GET /v1/invoices/in_1" {
			t.Errorf("requests = %v, want [GET /v1/invoices/in_1]", f.requests)
		}
	})

	t.Run("まだ支払われていない請求書は、支払い済みでないと読む", func(t *testing.T) {
		c := clientAgainst(t, &fakeStripe{status: http.StatusOK, body: openInvoice}, &parameterStore{value: testAPIKey})

		got, err := c.Invoice(ctx, "in_1")
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if got.Paid {
			t.Error("Paid = true, want false")
		}
	})

	t.Run("Parameter Store に置かれた鍵で Stripe を呼び、鍵を読むのは最初の 1 回だけにする", func(t *testing.T) {
		f, store := &fakeStripe{status: http.StatusOK, body: paidInvoice}, &parameterStore{value: testAPIKey}
		c := clientAgainst(t, f, store)

		for range 3 {
			if _, err := c.Invoice(ctx, "in_1"); err != nil {
				t.Fatalf("err = %v", err)
			}
		}
		if len(store.reads) != 1 || store.reads[0] != keyParameter {
			t.Errorf("parameter reads = %v, want [%s]", store.reads, keyParameter)
		}
		for _, key := range f.keys {
			if key != "Bearer "+testAPIKey {
				t.Errorf("Authorization = %q, want the key from Parameter Store", key)
			}
		}
	})

	t.Run("Stripe がエラーを返したら、失敗にする", func(t *testing.T) {
		c := clientAgainst(t, &fakeStripe{status: http.StatusNotFound, body: stripeError}, &parameterStore{value: testAPIKey})

		if _, err := c.Invoice(ctx, "in_missing"); err == nil {
			t.Error("err = nil, want error")
		}
	})

	unusable := map[string]*parameterStore{
		"鍵を読めないときは、Stripe を呼ばずに失敗にする":   {err: errors.New("parameter store is down")},
		"置かれた鍵が空のときは、Stripe を呼ばずに失敗にする": {value: ""},
	}
	for name, store := range unusable {
		t.Run(name, func(t *testing.T) {
			f := &fakeStripe{status: http.StatusOK, body: paidInvoice}
			c := clientAgainst(t, f, store)

			if _, err := c.Invoice(ctx, "in_1"); err == nil {
				t.Error("err = nil, want error")
			}
			if len(f.requests) != 0 {
				t.Errorf("requests = %v, want none", f.requests)
			}
		})
	}

	t.Run("鍵を読めなかったあとでも、読めるようになれば請求書を取れる", func(t *testing.T) {
		store := &parameterStore{err: errors.New("parameter store is down")}
		c := clientAgainst(t, &fakeStripe{status: http.StatusOK, body: paidInvoice}, store)
		if _, err := c.Invoice(ctx, "in_1"); err == nil {
			t.Fatal("err = nil, want error")
		}

		store.value, store.err = testAPIKey, nil

		if _, err := c.Invoice(ctx, "in_1"); err != nil {
			t.Errorf("err = %v", err)
		}
	})
}

func TestCharge(t *testing.T) {
	ctx := context.Background()

	t.Run("Stripe の支払いから、通貨と返金の累計を読む", func(t *testing.T) {
		f := &fakeStripe{status: http.StatusOK, body: refundedCharge}
		c := clientAgainst(t, f, &parameterStore{value: testAPIKey})

		got, err := c.Charge(ctx, "ch_1")
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		want := stripeevents.Charge{ID: "ch_1", Currency: "jpy", AmountRefunded: 300}
		if got != want {
			t.Errorf("charge = %+v, want %+v", got, want)
		}
		if len(f.requests) != 1 || f.requests[0] != "GET /v1/charges/ch_1" {
			t.Errorf("requests = %v, want [GET /v1/charges/ch_1]", f.requests)
		}
	})

	t.Run("Stripe がエラーを返したら、失敗にする", func(t *testing.T) {
		c := clientAgainst(t, &fakeStripe{status: http.StatusNotFound, body: stripeError}, &parameterStore{value: testAPIKey})

		if _, err := c.Charge(ctx, "ch_missing"); err == nil {
			t.Error("err = nil, want error")
		}
	})
}
