package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

const secretParameterNamesEnv = "ORIGIN_VERIFY_PARAMETERS"

type authorizer struct {
	acceptedSecrets [][]byte
}

func newAuthorizer(secrets []string) (authorizer, error) {
	if len(secrets) == 0 {
		return authorizer{}, errors.New("no secret to accept")
	}

	accepted := make([][]byte, 0, len(secrets))
	for _, secret := range secrets {
		// 空文字を受け付ける値にしない。値の入っていないヘッダーが通ってしまう。
		if secret == "" {
			return authorizer{}, errors.New("empty secret")
		}
		accepted = append(accepted, []byte(secret))
	}
	return authorizer{acceptedSecrets: accepted}, nil
}

// ヘッダーの名前をここに持たない。どのヘッダーを確かめるかは、API Gateway の identity sources だけで決める。
func (a authorizer) handle(_ context.Context, req events.APIGatewayV2CustomAuthorizerV2Request) (events.APIGatewayV2CustomAuthorizerSimpleResponse, error) {
	return events.APIGatewayV2CustomAuthorizerSimpleResponse{IsAuthorized: a.accepts(req.IdentitySource)}, nil
}

func (a authorizer) accepts(presentedValues []string) bool {
	matched := 0
	for _, presented := range presentedValues {
		for _, secret := range a.acceptedSecrets {
			matched |= subtle.ConstantTimeCompare([]byte(presented), secret)
		}
	}
	return matched == 1
}

type parameterGetter interface {
	GetParameters(ctx context.Context, params *ssm.GetParametersInput, optFns ...func(*ssm.Options)) (*ssm.GetParametersOutput, error)
}

func loadSecrets(ctx context.Context, client parameterGetter, names []string) ([]string, error) {
	out, err := client.GetParameters(ctx, &ssm.GetParametersInput{
		Names:          names,
		WithDecryption: aws.Bool(true),
	})
	if err != nil {
		return nil, fmt.Errorf("get parameters: %w", err)
	}
	// 読めた分だけで動かさない。入れ替えの途中で片方の値が欠けると、CloudFront からの呼び出しを断ってしまう。
	if len(out.InvalidParameters) > 0 {
		return nil, fmt.Errorf("parameters not found: %s", strings.Join(out.InvalidParameters, ", "))
	}

	secrets := make([]string, 0, len(out.Parameters))
	for _, parameter := range out.Parameters {
		secrets = append(secrets, aws.ToString(parameter.Value))
	}
	return secrets, nil
}

func main() {
	ctx := context.Background()

	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatalf("load AWS config: %v", err)
	}

	secrets, err := loadSecrets(ctx, ssm.NewFromConfig(cfg), strings.Split(os.Getenv(secretParameterNamesEnv), ","))
	if err != nil {
		log.Fatalf("load secrets: %v", err)
	}

	a, err := newAuthorizer(secrets)
	if err != nil {
		log.Fatalf("new authorizer: %v", err)
	}

	lambda.Start(a.handle)
}
