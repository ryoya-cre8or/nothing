package main

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

type fixedTotal int64

func (f fixedTotal) TotalAmountJPY(context.Context) (int64, error) {
	return int64(f), nil
}

type unreadableTotal struct{}

func (unreadableTotal) TotalAmountJPY(context.Context) (int64, error) {
	return 0, errors.New("unreadable")
}

func getCounter(t *testing.T, totals totalReader) events.APIGatewayV2HTTPResponse {
	t.Helper()
	res, err := handler{totals: totals}.handle(context.Background(), events.APIGatewayV2HTTPRequest{RouteKey: "GET /api/counter"})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	return res
}

func TestHandle(t *testing.T) {
	t.Run("まだ誰も払っていないとき、カウンターは累計額 0 だけを JSON で返す", func(t *testing.T) {
		res := getCounter(t, fixedTotal(0))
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

	t.Run("支払いがあったあと、カウンターはこれまでの累計額を円で返す", func(t *testing.T) {
		res := getCounter(t, fixedTotal(11100))
		if want := `{"totalAmountJpy":11100}`; res.Body != want {
			t.Errorf("Body = %s, want %s", res.Body, want)
		}
	})

	t.Run("カウンターの応答は、CloudFront には 5 秒持たせ、ブラウザには持たせないと伝える", func(t *testing.T) {
		res := getCounter(t, fixedTotal(0))
		if got, want := res.Headers["Cache-Control"], "max-age=0, s-maxage=5"; got != want {
			t.Errorf("Cache-Control = %q, want %q", got, want)
		}
	})

	t.Run("累計額を読めないとき、0 を返さずに失敗する", func(t *testing.T) {
		_, err := handler{totals: unreadableTotal{}}.handle(context.Background(), events.APIGatewayV2HTTPRequest{RouteKey: "GET /api/counter"})
		if err == nil {
			t.Fatal("err = nil, want error")
		}
	})

	t.Run("用意していないルートには 404 を返す", func(t *testing.T) {
		res, err := handler{totals: fixedTotal(0)}.handle(context.Background(), events.APIGatewayV2HTTPRequest{RouteKey: "POST /api/counter"})
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("StatusCode = %d, want %d", res.StatusCode, http.StatusNotFound)
		}
	})
}
