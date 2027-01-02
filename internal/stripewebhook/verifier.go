package stripewebhook

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

const minReloadInterval = 5 * time.Minute

type ParameterGetter interface {
	GetParameter(ctx context.Context, params *ssm.GetParameterInput, optFns ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
}

// 排他を持たない。Lambda の実行環境は、同時に 1 つのリクエストしか処理しない。
type Verifier struct {
	parameters ParameterGetter
	name       string
	now        func() time.Time

	secret   string
	loadedAt time.Time
}

func NewVerifier(parameters ParameterGetter, secretParameterName string) *Verifier {
	return &Verifier{parameters: parameters, name: secretParameterName, now: time.Now}
}

func (v *Verifier) SignedBody(ctx context.Context, req events.APIGatewayV2HTTPRequest) ([]byte, error) {
	if v.secret == "" {
		if err := v.load(ctx); err != nil {
			return nil, err
		}
	}

	body, err := SignedBody(req, v.secret)
	// 検証に落ちるたびに読み直さない。偽のリクエストの数だけ Parameter Store を呼ぶことになる。
	if !errors.Is(err, ErrUnverified) || v.now().Sub(v.loadedAt) < minReloadInterval {
		return body, err
	}

	if err := v.load(ctx); err != nil {
		return nil, err
	}
	return SignedBody(req, v.secret)
}

func (v *Verifier) load(ctx context.Context) error {
	out, err := v.parameters.GetParameter(ctx, &ssm.GetParameterInput{
		Name:           aws.String(v.name),
		WithDecryption: aws.Bool(true),
	})
	if err != nil {
		return fmt.Errorf("get signing secret: %w", err)
	}

	secret := aws.ToString(out.Parameter.Value)
	// 空の値で検証しない。鍵が空の署名は、誰にでも作れる。
	if secret == "" {
		return errors.New("signing secret is empty")
	}

	v.secret = secret
	v.loadedAt = v.now()
	return nil
}
