package main

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

type notifications struct {
	failOn  string
	handled []string
}

func (n *notifications) Handle(_ context.Context, body []byte) error {
	if string(body) == n.failOn {
		return errors.New("cannot handle")
	}
	n.handled = append(n.handled, string(body))
	return nil
}

func TestHandle(t *testing.T) {
	ctx := context.Background()
	body := `{"id":"evt_1", "type":"v1.invoice.paid"}` + "\n"

	t.Run("キューから届いたメッセージの本文を、そのまま処理に渡す", func(t *testing.T) {
		n := &notifications{}

		err := worker{notifications: n}.handle(ctx, events.SQSEvent{Records: []events.SQSMessage{{MessageId: "m1", Body: body}}})
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(n.handled) != 1 || n.handled[0] != body {
			t.Errorf("handled %q, want [%q]", n.handled, body)
		}
	})

	t.Run("処理に失敗したら失敗を返し、キューに配り直させる", func(t *testing.T) {
		n := &notifications{failOn: body}

		err := worker{notifications: n}.handle(ctx, events.SQSEvent{Records: []events.SQSMessage{{MessageId: "m1", Body: body}}})
		if err == nil {
			t.Error("err = nil, want error")
		}
	})
}
