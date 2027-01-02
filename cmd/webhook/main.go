package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"github.com/ryoya-cre8or/nothing/internal/stripewebhook"
)

type bodyVerifier interface {
	SignedBody(ctx context.Context, req events.APIGatewayV2HTTPRequest) ([]byte, error)
}

type messageSender interface {
	SendMessage(ctx context.Context, params *sqs.SendMessageInput, optFns ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
}

type receiver struct {
	verifier bodyVerifier
	queue    messageSender
	queueURL string
}

// 本文を解釈しない。ここでの仕事を検証と 1 回の送信だけにして、Stripe に速く 2xx を返す。
func (r receiver) handle(ctx context.Context, req events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	body, err := r.verifier.SignedBody(ctx, req)
	if errors.Is(err, stripewebhook.ErrUnverified) {
		log.Printf("rejected: %v", err)
		return events.APIGatewayV2HTTPResponse{StatusCode: http.StatusBadRequest}, nil
	}
	if err != nil {
		return events.APIGatewayV2HTTPResponse{}, err
	}

	// 送れなかったときに 200 を返さない。Stripe が送り直すのは、2xx 以外が返ったときだけ。
	if _, err := r.queue.SendMessage(ctx, &sqs.SendMessageInput{
		QueueUrl:    aws.String(r.queueURL),
		MessageBody: aws.String(string(body)),
	}); err != nil {
		return events.APIGatewayV2HTTPResponse{}, fmt.Errorf("send to queue: %w", err)
	}
	return events.APIGatewayV2HTTPResponse{StatusCode: http.StatusOK}, nil
}

func requiredEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("%s is not set", name)
	}
	return value
}

func main() {
	queueURL := requiredEnv("EVENTS_QUEUE_URL")
	secretParameter := requiredEnv("SIGNING_SECRET_PARAMETER")

	cfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		log.Fatalf("load aws config: %v", err)
	}

	lambda.Start(receiver{
		verifier: stripewebhook.NewVerifier(ssm.NewFromConfig(cfg), secretParameter),
		queue:    sqs.NewFromConfig(cfg),
		queueURL: queueURL,
	}.handle)
}
