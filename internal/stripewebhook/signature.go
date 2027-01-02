package stripewebhook

import (
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/aws/aws-lambda-go/events"
	"github.com/stripe/stripe-go/v87/webhook"
)

var ErrUnverified = errors.New("stripewebhook: request is not verified as sent by stripe")

func SignedBody(req events.APIGatewayV2HTTPRequest, secret string) ([]byte, error) {
	body := []byte(req.Body)
	if req.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(req.Body)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUnverified, err)
		}
		body = decoded
	}

	// webhook.ConstructEvent を使わない。本文の解釈までする関数で、Stripe の API の版が SDK と違うイベントや thin events を、署名が正しくても拒む。
	if err := webhook.ValidatePayload(body, req.Headers["stripe-signature"], secret); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnverified, err)
	}
	return body, nil
}
