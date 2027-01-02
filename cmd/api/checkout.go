package main

import (
	"context"
	"fmt"

	"github.com/stripe/stripe-go/v87"
)

type plan string

const (
	planMonthly100   plan = "monthly-100"
	planMonthly1000  plan = "monthly-1000"
	planMonthly10000 plan = "monthly-10000"
)

// Price の ID を持たない。ID は Stripe のサンドボックスと本番で違い、lookup_key は同じ値にそろえられる。
var priceLookupKeys = map[plan]string{
	planMonthly100:   "nothing_monthly_100",
	planMonthly1000:  "nothing_monthly_1000",
	planMonthly10000: "nothing_monthly_10000",
}

type stripeCheckout struct {
	stripe    *stripe.Client
	returnURL string
}

func (s stripeCheckout) ClientSecret(ctx context.Context, p plan) (string, error) {
	priceID, err := s.activePriceID(ctx, p)
	if err != nil {
		return "", err
	}

	session, err := s.stripe.V1CheckoutSessions.Create(ctx, &stripe.CheckoutSessionCreateParams{
		UIMode: stripe.String(stripe.CheckoutSessionUIModeElements),
		Mode:   stripe.String(stripe.CheckoutSessionModeSubscription),
		LineItems: []*stripe.CheckoutSessionCreateLineItemParams{
			{Price: stripe.String(priceID), Quantity: stripe.Int64(1)},
		},
		// 決済手段を Stripe のダッシュボードの設定だけに任せない。設定でほかの手段を有効にすると、確かめていない手段が画面に出る。
		AllowedPaymentMethodTypes: stripe.StringSlice([]string{string(stripe.PaymentMethodTypeCard)}),
		ReturnURL:                 stripe.String(s.returnURL),
	})
	if err != nil {
		return "", fmt.Errorf("create checkout session: %w", err)
	}
	return session.ClientSecret, nil
}

func (s stripeCheckout) activePriceID(ctx context.Context, p plan) (string, error) {
	lookupKey, ok := priceLookupKeys[p]
	if !ok {
		return "", fmt.Errorf("plan %q has no price", p)
	}

	prices := s.stripe.V1Prices.List(ctx, &stripe.PriceListParams{
		LookupKeys: stripe.StringSlice([]string{lookupKey}),
		Active:     stripe.Bool(true),
	})
	for price, err := range prices.All(ctx) {
		if err != nil {
			return "", fmt.Errorf("find price %s: %w", lookupKey, err)
		}
		return price.ID, nil
	}
	return "", fmt.Errorf("no active price has lookup key %s", lookupKey)
}
