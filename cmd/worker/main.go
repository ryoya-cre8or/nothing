package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"github.com/ryoya-cre8or/nothing/internal/ledger"
	"github.com/ryoya-cre8or/nothing/internal/stripeapi"
	"github.com/ryoya-cre8or/nothing/internal/stripeevents"
)

type notificationHandler interface {
	Handle(ctx context.Context, body []byte) error
}

type worker struct {
	notifications notificationHandler
}

// 失敗したメッセージだけを報告する形（ReportBatchItemFailures）にしない。キューからは 1 件ずつ受け取る設定にするので、1 件の失敗がほかのメッセージを巻き込まない。
func (w worker) handle(ctx context.Context, batch events.SQSEvent) error {
	for _, message := range batch.Records {
		if err := w.notifications.Handle(ctx, []byte(message.Body)); err != nil {
			return fmt.Errorf("message %s: %w", message.MessageId, err)
		}
	}
	return nil
}

func requiredEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("%s is not set", name)
	}
	return value
}

func main() {
	table := requiredEnv("TABLE_NAME")
	apiKeyParameter := requiredEnv("STRIPE_API_KEY_PARAMETER")

	cfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		log.Fatalf("load aws config: %v", err)
	}

	stripe := stripeapi.NewClient(ssm.NewFromConfig(cfg), apiKeyParameter)
	lambda.Start(worker{notifications: stripeevents.Handler{
		Invoices: stripe,
		Charges:  stripe,
		Ledger:   ledger.New(dynamodb.NewFromConfig(cfg), table),
	}}.handle)
}
