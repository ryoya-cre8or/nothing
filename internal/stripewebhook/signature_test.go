package stripewebhook

import (
	"bytes"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/stripe/stripe-go/v87/webhook"
)

const secret = "whsec_test"

var payload = []byte(`{"id":"evt_test","type":"v1.invoice.paid"}`)

func signedBy(t *testing.T, signingSecret string, signedAt time.Time) events.APIGatewayV2HTTPRequest {
	t.Helper()
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{
		Payload:   payload,
		Secret:    signingSecret,
		Timestamp: signedAt,
	})
	return events.APIGatewayV2HTTPRequest{
		Headers: map[string]string{"stripe-signature": signed.Header},
		Body:    string(payload),
	}
}

func assertUnverified(t *testing.T, req events.APIGatewayV2HTTPRequest) {
	t.Helper()
	body, err := SignedBody(req, secret)
	if !errors.Is(err, ErrUnverified) {
		t.Errorf("err = %v, want ErrUnverified", err)
	}
	if body != nil {
		t.Errorf("body = %s, want nil", body)
	}
}

func TestSignedBody(t *testing.T) {
	t.Run("Stripe が署名した本文を、1 バイトも変えずに返す", func(t *testing.T) {
		body, err := SignedBody(signedBy(t, secret, time.Now()), secret)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if !bytes.Equal(body, payload) {
			t.Errorf("body = %s, want %s", body, payload)
		}
	})

	t.Run("本文が base64 で届いても、署名を確かめて元の本文を返す", func(t *testing.T) {
		req := signedBy(t, secret, time.Now())
		req.Body = base64.StdEncoding.EncodeToString(payload)
		req.IsBase64Encoded = true

		body, err := SignedBody(req, secret)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if !bytes.Equal(body, payload) {
			t.Errorf("body = %s, want %s", body, payload)
		}
	})

	t.Run("署名のヘッダーが無いリクエストを拒む", func(t *testing.T) {
		assertUnverified(t, events.APIGatewayV2HTTPRequest{Body: string(payload)})
	})

	t.Run("別の秘密で署名されたリクエストを拒む", func(t *testing.T) {
		assertUnverified(t, signedBy(t, "whsec_other", time.Now()))
	})

	t.Run("署名のあとで本文が書き換えられたリクエストを拒む", func(t *testing.T) {
		req := signedBy(t, secret, time.Now())
		req.Body = `{"id":"evt_forged","type":"v1.invoice.paid"}`
		assertUnverified(t, req)
	})

	t.Run("5 分より前に署名されたリクエストを拒む", func(t *testing.T) {
		assertUnverified(t, signedBy(t, secret, time.Now().Add(-6*time.Minute)))
	})

	t.Run("base64 として読めない本文を拒む", func(t *testing.T) {
		req := signedBy(t, secret, time.Now())
		req.IsBase64Encoded = true
		assertUnverified(t, req)
	})
}
