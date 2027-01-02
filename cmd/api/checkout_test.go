package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stripe/stripe-go/v87"
)

const (
	onePrice    = `{"object":"list","has_more":false,"data":[{"id":"price_found","object":"price"}]}`
	noPrice     = `{"object":"list","has_more":false,"data":[]}`
	oneSession  = `{"id":"cs_1","object":"checkout.session","client_secret":"cs_1_secret"}`
	stripeError = `{"error":{"type":"invalid_request_error","message":"refused"}}`
)

type stripeRequest struct {
	method string
	path   string
	form   url.Values
}

type fakeStripe struct {
	prices         string
	session        string
	sessionStatus  int
	requests       []stripeRequest
	sessionCreated *stripeRequest
}

func (f *fakeStripe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	req := stripeRequest{method: r.Method, path: r.URL.Path, form: r.Form}
	f.requests = append(f.requests, req)

	switch r.Method + " " + r.URL.Path {
	case "GET /v1/prices":
		_, _ = w.Write([]byte(f.prices))
	case "POST /v1/checkout/sessions":
		f.sessionCreated = &req
		w.WriteHeader(f.sessionStatus)
		_, _ = w.Write([]byte(f.session))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func checkoutAgainst(t *testing.T, f *fakeStripe) stripeCheckout {
	t.Helper()
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)

	backends := stripe.NewBackendsWithConfig(&stripe.BackendConfig{
		URL:               stripe.String(server.URL),
		MaxNetworkRetries: stripe.Int64(0),
		LeveledLogger:     &stripe.LeveledLogger{Level: stripe.LevelNull},
	})
	return stripeCheckout{
		stripe:    stripe.NewClient("key-for-test", stripe.WithBackends(backends)),
		returnURL: "https://nothing.example/",
	}
}

func TestStripeCheckout(t *testing.T) {
	for p, lookupKey := range map[plan]string{
		planMonthly100:   "nothing_monthly_100",
		planMonthly1000:  "nothing_monthly_1000",
		planMonthly10000: "nothing_monthly_10000",
	} {
		t.Run("段 "+string(p)+" の Price は、lookup_key が "+lookupKey+" の有効なものを Stripe から探す", func(t *testing.T) {
			f := &fakeStripe{prices: onePrice, session: oneSession, sessionStatus: http.StatusOK}
			if _, err := checkoutAgainst(t, f).ClientSecret(context.Background(), p); err != nil {
				t.Fatalf("err = %v", err)
			}
			search := f.requests[0]
			if search.method != http.MethodGet || search.path != "/v1/prices" {
				t.Fatalf("first request = %s %s, want GET /v1/prices", search.method, search.path)
			}
			if got := search.form.Get("lookup_keys[0]"); got != lookupKey {
				t.Errorf("lookup_keys[0] = %q, want %q", got, lookupKey)
			}
			if got := search.form.Get("active"); got != "true" {
				t.Errorf("active = %q, want true", got)
			}
		})
	}

	t.Run("Checkout Session は、見つけた Price 1 つの定期課金を、自分の画面に埋め込む形で、カードだけで受けるように作る", func(t *testing.T) {
		f := &fakeStripe{prices: onePrice, session: oneSession, sessionStatus: http.StatusOK}
		if _, err := checkoutAgainst(t, f).ClientSecret(context.Background(), planMonthly1000); err != nil {
			t.Fatalf("err = %v", err)
		}
		if f.sessionCreated == nil {
			t.Fatal("no checkout session was created")
		}
		for name, want := range map[string]string{
			"mode":                            "subscription",
			"ui_mode":                         "elements",
			"line_items[0][price]":            "price_found",
			"line_items[0][quantity]":         "1",
			"allowed_payment_method_types[0]": "card",
			"return_url":                      "https://nothing.example/",
		} {
			if got := f.sessionCreated.form.Get(name); got != want {
				t.Errorf("%s = %q, want %q", name, got, want)
			}
		}
		if got := f.sessionCreated.form["allowed_payment_method_types[1]"]; got != nil {
			t.Errorf("allowed_payment_method_types[1] = %q, want none", got)
		}
	})

	t.Run("作った Checkout Session の client secret を返す", func(t *testing.T) {
		f := &fakeStripe{prices: onePrice, session: oneSession, sessionStatus: http.StatusOK}
		secret, err := checkoutAgainst(t, f).ClientSecret(context.Background(), planMonthly1000)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if secret != "cs_1_secret" {
			t.Errorf("client secret = %q, want cs_1_secret", secret)
		}
	})

	t.Run("lookup_key に当たる有効な Price が Stripe に無いとき、Checkout Session を作らずに失敗する", func(t *testing.T) {
		f := &fakeStripe{prices: noPrice, session: oneSession, sessionStatus: http.StatusOK}
		if _, err := checkoutAgainst(t, f).ClientSecret(context.Background(), planMonthly1000); err == nil {
			t.Error("err = nil, want an error")
		}
		if f.sessionCreated != nil {
			t.Error("a checkout session was created")
		}
	})

	t.Run("用意していない段では、Stripe に問い合わせずに失敗する", func(t *testing.T) {
		f := &fakeStripe{prices: onePrice, session: oneSession, sessionStatus: http.StatusOK}
		if _, err := checkoutAgainst(t, f).ClientSecret(context.Background(), plan("monthly-1")); err == nil {
			t.Error("err = nil, want an error")
		}
		if len(f.requests) != 0 {
			t.Errorf("requests to stripe = %d, want 0", len(f.requests))
		}
	})

	t.Run("Stripe が Checkout Session の作成を断ったとき、client secret を返さずに失敗する", func(t *testing.T) {
		f := &fakeStripe{prices: onePrice, session: stripeError, sessionStatus: http.StatusBadRequest}
		secret, err := checkoutAgainst(t, f).ClientSecret(context.Background(), planMonthly1000)
		if err == nil {
			t.Error("err = nil, want an error")
		}
		if secret != "" {
			t.Errorf("client secret = %q, want empty", secret)
		}
	})
}
