package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/stripe/stripe-go/v87"
)

const routePostCheckoutSessions = "POST /api/checkout-sessions"

type clientSecretIssuer interface {
	ClientSecret(ctx context.Context, p plan) (string, error)
}

type checkoutSessionRequest struct {
	Plan plan `json:"plan"`
}

type checkoutSession struct {
	ClientSecret string `json:"clientSecret"`
}

func (h handler) postCheckoutSessions(ctx context.Context, req events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	var in checkoutSessionRequest
	if err := json.Unmarshal([]byte(req.Body), &in); err != nil {
		return events.APIGatewayV2HTTPResponse{StatusCode: http.StatusBadRequest}, nil
	}
	if _, offered := priceLookupKeys[in.Plan]; !offered {
		return events.APIGatewayV2HTTPResponse{StatusCode: http.StatusBadRequest}, nil
	}

	secret, err := h.checkout.ClientSecret(ctx, in.Plan)
	if err != nil {
		return events.APIGatewayV2HTTPResponse{}, err
	}

	body, err := json.Marshal(checkoutSession{ClientSecret: secret})
	if err != nil {
		return events.APIGatewayV2HTTPResponse{}, err
	}
	return events.APIGatewayV2HTTPResponse{
		StatusCode: http.StatusCreated,
		Headers: map[string]string{
			"Content-Type":  "application/json",
			"Cache-Control": "no-store",
		},
		Body: string(body),
	}, nil
}

type parameterGetter interface {
	GetParameter(ctx context.Context, in *ssm.GetParameterInput, opts ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
}

// 起動のときに鍵を読まない。鍵がまだ置かれていない、または読めないと Lambda ごと起動に失敗し、鍵を使わないカウンターまで止まる。
type lazyStripeCheckout struct {
	parameters   parameterGetter
	keyParameter string
	returnURL    string
	connect      func(apiKey string) *stripe.Client

	mu     sync.Mutex
	client *stripe.Client
}

func (l *lazyStripeCheckout) ClientSecret(ctx context.Context, p plan) (string, error) {
	client, err := l.stripeClient(ctx)
	if err != nil {
		return "", err
	}
	return stripeCheckout{stripe: client, returnURL: l.returnURL}.ClientSecret(ctx, p)
}

// sync.Once を使わない。読めなかった結果まで覚えてしまい、鍵を置いたあとも Lambda が入れ替わるまで失敗し続ける。
func (l *lazyStripeCheckout) stripeClient(ctx context.Context) (*stripe.Client, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.client != nil {
		return l.client, nil
	}
	if l.keyParameter == "" || l.returnURL == "" {
		return nil, errors.New("checkout is not configured")
	}

	out, err := l.parameters.GetParameter(ctx, &ssm.GetParameterInput{
		Name:           aws.String(l.keyParameter),
		WithDecryption: aws.Bool(true),
	})
	if err != nil {
		return nil, fmt.Errorf("read stripe api key: %w", err)
	}
	l.client = l.connect(aws.ToString(out.Parameter.Value))
	return l.client, nil
}
