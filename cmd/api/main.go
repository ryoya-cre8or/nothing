package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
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

func main() {
	table := os.Getenv("TABLE_NAME")
	if table == "" {
		log.Fatal("TABLE_NAME is not set")
	}
	cfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		log.Fatalf("load aws config: %v", err)
	}

	lambda.Start(handler{totals: tableTotal{db: dynamodb.NewFromConfig(cfg), table: table}}.handle)
}
