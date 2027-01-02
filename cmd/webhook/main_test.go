package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"github.com/ryoya-cre8or/nothing/internal/stripewebhook"
)

const queueURL = "https://sqs.ap-northeast-1.amazonaws.com/000000000000/nothing-stripe-events"

type verified struct {
	body []byte
}

func (v verified) SignedBody(context.Context, events.APIGatewayV2HTTPRequest) ([]byte, error) {
	return v.body, nil
}

type failing struct {
	err error
}

func (f failing) SignedBody(context.Context, events.APIGatewayV2HTTPRequest) ([]byte, error) {
	return nil, f.err
}

type queue struct {
	err  error
	sent []*sqs.SendMessageInput
}

func (q *queue) SendMessage(_ context.Context, params *sqs.SendMessageInput, _ ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	if q.err != nil {
		return nil, q.err
	}
	q.sent = append(q.sent, params)
	return &sqs.SendMessageOutput{}, nil
}

func TestHandle(t *testing.T) {
	ctx := context.Background()
	body := []byte(`{"id":"evt_test", "type":"v1.invoice.paid"}` + "\n")

	t.Run("Stripe が署名した本文を、1 バイトも変えずにキューへ 1 件入れて 200 を返す", func(t *testing.T) {
		q := &queue{}
		res, err := receiver{verifier: verified{body: body}, queue: q, queueURL: queueURL}.handle(ctx, events.APIGatewayV2HTTPRequest{})
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if res.StatusCode != http.StatusOK {
			t.Errorf("status = %d, want 200", res.StatusCode)
		}
		if len(q.sent) != 1 {
			t.Fatalf("sent %d messages, want 1", len(q.sent))
		}
		if got := aws.ToString(q.sent[0].MessageBody); got != string(body) {
			t.Errorf("message body = %q, want %q", got, body)
		}
		if got := aws.ToString(q.sent[0].QueueUrl); got != queueURL {
			t.Errorf("queue url = %q, want %q", got, queueURL)
		}
	})

	t.Run("Stripe の署名を確かめられないリクエストは 400 で断り、キューに入れない", func(t *testing.T) {
		q := &queue{}
		unverified := fmt.Errorf("%w: no valid signature", stripewebhook.ErrUnverified)
		res, err := receiver{verifier: failing{err: unverified}, queue: q, queueURL: queueURL}.handle(ctx, events.APIGatewayV2HTTPRequest{})
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if res.StatusCode != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", res.StatusCode)
		}
		if len(q.sent) != 0 {
			t.Errorf("sent %d messages, want 0", len(q.sent))
		}
	})

	t.Run("署名用の秘密を読めないときは、失敗を返して Stripe に送り直させ、キューに入れない", func(t *testing.T) {
		q := &queue{}
		_, err := receiver{verifier: failing{err: errors.New("parameter store is down")}, queue: q, queueURL: queueURL}.handle(ctx, events.APIGatewayV2HTTPRequest{})
		if err == nil {
			t.Error("err = nil, want error")
		}
		if len(q.sent) != 0 {
			t.Errorf("sent %d messages, want 0", len(q.sent))
		}
	})

	t.Run("キューに入れられなかったときは、失敗を返して Stripe に送り直させる", func(t *testing.T) {
		q := &queue{err: errors.New("queue is down")}
		_, err := receiver{verifier: verified{body: body}, queue: q, queueURL: queueURL}.handle(ctx, events.APIGatewayV2HTTPRequest{})
		if err == nil {
			t.Error("err = nil, want error")
		}
	})
}
