package main

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/stripe/stripe-go/v87"
)

type issuedSecret struct {
	secret string
	err    error
	asked  []plan
}

func (i *issuedSecret) ClientSecret(_ context.Context, p plan) (string, error) {
	i.asked = append(i.asked, p)
	return i.secret, i.err
}

func postCheckoutSessions(h handler, body string) (events.APIGatewayV2HTTPResponse, error) {
	return h.handle(context.Background(), events.APIGatewayV2HTTPRequest{RouteKey: "POST /api/checkout-sessions", Body: body})
}

func TestPostCheckoutSessions(t *testing.T) {
	t.Run("用意している段で申し込むと、その段の client secret だけを 201 の JSON で返す", func(t *testing.T) {
		issuer := &issuedSecret{secret: "cs_1_secret"}
		res, err := postCheckoutSessions(handler{checkout: issuer}, `{"plan":"monthly-1000"}`)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if res.StatusCode != http.StatusCreated {
			t.Errorf("StatusCode = %d, want %d", res.StatusCode, http.StatusCreated)
		}
		if got := res.Headers["Content-Type"]; got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		if want := `{"clientSecret":"cs_1_secret"}`; res.Body != want {
			t.Errorf("Body = %s, want %s", res.Body, want)
		}
		if len(issuer.asked) != 1 || issuer.asked[0] != planMonthly1000 {
			t.Errorf("asked plans = %v, want [%s]", issuer.asked, planMonthly1000)
		}
	})

	t.Run("client secret の応答は、どこにも保存させない", func(t *testing.T) {
		res, _ := postCheckoutSessions(handler{checkout: &issuedSecret{secret: "cs_1_secret"}}, `{"plan":"monthly-100"}`)
		if got := res.Headers["Cache-Control"]; got != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", got)
		}
	})

	for name, body := range map[string]string{
		"用意していない段":       `{"plan":"monthly-1"}`,
		"段を選んでいない本文":     `{}`,
		"JSON として読めない本文": `plan=monthly-1000`,
	} {
		t.Run(name+"には、client secret を取りに行かず 400 を返す", func(t *testing.T) {
			issuer := &issuedSecret{secret: "cs_1_secret"}
			res, err := postCheckoutSessions(handler{checkout: issuer}, body)
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if res.StatusCode != http.StatusBadRequest {
				t.Errorf("StatusCode = %d, want %d", res.StatusCode, http.StatusBadRequest)
			}
			if len(issuer.asked) != 0 {
				t.Errorf("asked plans = %v, want none", issuer.asked)
			}
		})
	}

	t.Run("client secret を取れなかったときは、応答を作らず失敗にする", func(t *testing.T) {
		_, err := postCheckoutSessions(handler{checkout: &issuedSecret{err: errors.New("stripe is down")}}, `{"plan":"monthly-1000"}`)
		if err == nil {
			t.Error("err = nil, want an error")
		}
	})
}

type storedKey struct {
	value string
	err   error
	reads []*ssm.GetParameterInput
}

func (s *storedKey) GetParameter(_ context.Context, in *ssm.GetParameterInput, _ ...func(*ssm.Options)) (*ssm.GetParameterOutput, error) {
	s.reads = append(s.reads, in)
	if s.err != nil {
		return nil, s.err
	}
	return &ssm.GetParameterOutput{Parameter: &types.Parameter{Value: aws.String(s.value)}}, nil
}

func lazyCheckoutAgainst(t *testing.T, key *storedKey) (*lazyStripeCheckout, *[]string) {
	t.Helper()
	working := checkoutAgainst(t, &fakeStripe{prices: onePrice, session: oneSession, sessionStatus: http.StatusOK})
	var connectedWith []string
	return &lazyStripeCheckout{
		parameters:   key,
		keyParameter: "/nothing/stripe/key-for-test",
		returnURL:    working.returnURL,
		connect: func(apiKey string) *stripe.Client {
			connectedWith = append(connectedWith, apiKey)
			return working.stripe
		},
	}, &connectedWith
}

func TestLazyStripeCheckout(t *testing.T) {
	t.Run("Stripe の鍵は、最初の申し込みで Parameter Store から復号して読み、2 回目からは読み直さない", func(t *testing.T) {
		key := &storedKey{value: "key-for-test"}
		checkout, connectedWith := lazyCheckoutAgainst(t, key)
		for range 2 {
			if secret, err := checkout.ClientSecret(context.Background(), planMonthly1000); err != nil || secret != "cs_1_secret" {
				t.Fatalf("client secret = %q, err = %v", secret, err)
			}
		}
		if len(key.reads) != 1 {
			t.Fatalf("reads of the key = %d, want 1", len(key.reads))
		}
		if got := aws.ToString(key.reads[0].Name); got != "/nothing/stripe/key-for-test" {
			t.Errorf("parameter name = %q", got)
		}
		if !aws.ToBool(key.reads[0].WithDecryption) {
			t.Error("the key was read without decryption")
		}
		if len(*connectedWith) != 1 || (*connectedWith)[0] != "key-for-test" {
			t.Errorf("stripe was connected with %v, want the stored key once", *connectedWith)
		}
	})

	t.Run("鍵を読めなかった申し込みは失敗にし、次の申し込みでもう一度読みに行く", func(t *testing.T) {
		key := &storedKey{err: errors.New("parameter not found")}
		checkout, _ := lazyCheckoutAgainst(t, key)
		if _, err := checkout.ClientSecret(context.Background(), planMonthly1000); err == nil {
			t.Error("err = nil, want an error")
		}

		key.value, key.err = "key-for-test", nil
		if _, err := checkout.ClientSecret(context.Background(), planMonthly1000); err != nil {
			t.Errorf("err after the key was stored = %v", err)
		}
	})

	t.Run("鍵の置き場所か戻り先の URL が設定されていないときは、鍵を読まずに失敗にする", func(t *testing.T) {
		for _, unset := range []func(*lazyStripeCheckout){
			func(l *lazyStripeCheckout) { l.keyParameter = "" },
			func(l *lazyStripeCheckout) { l.returnURL = "" },
		} {
			key := &storedKey{value: "key-for-test"}
			checkout, _ := lazyCheckoutAgainst(t, key)
			unset(checkout)
			if _, err := checkout.ClientSecret(context.Background(), planMonthly1000); err == nil {
				t.Error("err = nil, want an error")
			}
			if len(key.reads) != 0 {
				t.Errorf("reads of the key = %d, want 0", len(key.reads))
			}
		}
	})
}
