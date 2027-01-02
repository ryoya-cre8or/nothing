package stripeapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/stripe/stripe-go/v87"

	"github.com/ryoya-cre8or/nothing/internal/stripeevents"
)

type ParameterGetter interface {
	GetParameter(ctx context.Context, params *ssm.GetParameterInput, optFns ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
}

type Client struct {
	parameters   ParameterGetter
	keyParameter string
	connect      func(apiKey string) *stripe.Client

	connected *stripe.Client
}

func NewClient(parameters ParameterGetter, apiKeyParameterName string) *Client {
	return &Client{
		parameters:   parameters,
		keyParameter: apiKeyParameterName,
		connect:      func(apiKey string) *stripe.Client { return stripe.NewClient(apiKey) },
	}
}

func (c *Client) Invoice(ctx context.Context, id string) (stripeevents.Invoice, error) {
	api, err := c.api(ctx)
	if err != nil {
		return stripeevents.Invoice{}, err
	}

	invoice, err := api.V1Invoices.Retrieve(ctx, id, nil)
	if err != nil {
		return stripeevents.Invoice{}, fmt.Errorf("retrieve invoice: %w", err)
	}

	customerID := ""
	if invoice.Customer != nil {
		customerID = invoice.Customer.ID
	}
	return stripeevents.Invoice{
		ID:         invoice.ID,
		CustomerID: customerID,
		Currency:   string(invoice.Currency),
		AmountPaid: invoice.AmountPaid,
		Paid:       invoice.Status == stripe.InvoiceStatusPaid,
	}, nil
}

func (c *Client) Charge(ctx context.Context, id string) (stripeevents.Charge, error) {
	api, err := c.api(ctx)
	if err != nil {
		return stripeevents.Charge{}, err
	}

	charge, err := api.V1Charges.Retrieve(ctx, id, nil)
	if err != nil {
		return stripeevents.Charge{}, fmt.Errorf("retrieve charge: %w", err)
	}
	return stripeevents.Charge{
		ID:             charge.ID,
		Currency:       string(charge.Currency),
		AmountRefunded: charge.AmountRefunded,
	}, nil
}

// 鍵を環境変数で受け取らない。環境変数は、関数の設定を読める人すべてに平文で見える。
func (c *Client) api(ctx context.Context) (*stripe.Client, error) {
	if c.connected != nil {
		return c.connected, nil
	}

	out, err := c.parameters.GetParameter(ctx, &ssm.GetParameterInput{
		Name:           aws.String(c.keyParameter),
		WithDecryption: aws.Bool(true),
	})
	if err != nil {
		return nil, fmt.Errorf("get stripe api key: %w", err)
	}
	apiKey := aws.ToString(out.Parameter.Value)
	if apiKey == "" {
		return nil, errors.New("stripe api key is empty")
	}

	c.connected = c.connect(apiKey)
	return c.connected, nil
}
