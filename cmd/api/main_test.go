package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

func TestHandle(t *testing.T) {
	t.Run("まだ誰も払っていないとき、カウンターは累計額 0 だけを JSON で返す", func(t *testing.T) {
		res, err := handle(context.Background(), events.APIGatewayV2HTTPRequest{RouteKey: "GET /api/counter"})
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if res.StatusCode != http.StatusOK {
			t.Errorf("StatusCode = %d, want %d", res.StatusCode, http.StatusOK)
		}
		if got := res.Headers["Content-Type"]; got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		if want := `{"totalAmountJpy":0}`; res.Body != want {
			t.Errorf("Body = %s, want %s", res.Body, want)
		}
	})

	t.Run("用意していないルートには 404 を返す", func(t *testing.T) {
		res, err := handle(context.Background(), events.APIGatewayV2HTTPRequest{RouteKey: "POST /api/counter"})
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("StatusCode = %d, want %d", res.StatusCode, http.StatusNotFound)
		}
	})
}
