package main

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
)

const routeGetCounter = "GET /api/counter"

type counter struct {
	TotalAmountJPY int64 `json:"totalAmountJpy"`
}

type totalReader interface {
	TotalAmountJPY(ctx context.Context) (int64, error)
}

type handler struct {
	totals totalReader
}

func (h handler) handle(ctx context.Context, req events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	if req.RouteKey != routeGetCounter {
		return events.APIGatewayV2HTTPResponse{StatusCode: http.StatusNotFound}, nil
	}

	// 読めなかったときに 0 で返さない。「まだ誰も払っていない」という嘘が、キャッシュに 60 秒残る。
	total, err := h.totals.TotalAmountJPY(ctx)
	if err != nil {
		return events.APIGatewayV2HTTPResponse{}, err
	}

	body, err := json.Marshal(counter{TotalAmountJPY: total})
	if err != nil {
		return events.APIGatewayV2HTTPResponse{}, err
	}
	return events.APIGatewayV2HTTPResponse{
		StatusCode: http.StatusOK,
		Headers: map[string]string{
			"Content-Type":  "application/json",
			"Cache-Control": "max-age=60",
		},
		Body: string(body),
	}, nil
}

type nobodyPaidYet struct{}

func (nobodyPaidYet) TotalAmountJPY(context.Context) (int64, error) {
	return 0, nil
}

func main() {
	lambda.Start(handler{totals: nobodyPaidYet{}}.handle)
}
