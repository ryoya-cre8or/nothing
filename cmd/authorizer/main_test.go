package main

import (
	"context"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
)

func TestHandle(t *testing.T) {
	tests := []struct {
		name            string
		acceptedSecrets []string
		identitySource  []string
		want            bool
	}{
		{"CloudFront が付けた値と同じなら通す", []string{"current"}, []string{"current"}, true},
		{"入れ替えの途中は、古い値でも通す", []string{"old", "new"}, []string{"old"}, true},
		{"入れ替えの途中は、新しい値でも通す", []string{"old", "new"}, []string{"new"}, true},
		{"値が違えば断る", []string{"current"}, []string{"guess"}, false},
		{"値の一部だけが合っていても断る", []string{"current"}, []string{"curr"}, false},
		{"値が空なら断る", []string{"current"}, []string{""}, false},
		{"値が無ければ断る", []string{"current"}, nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := newAuthorizer(tt.acceptedSecrets)
			if err != nil {
				t.Fatalf("err = %v", err)
			}

			res, err := a.handle(context.Background(), events.APIGatewayV2CustomAuthorizerV2Request{IdentitySource: tt.identitySource})
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if res.IsAuthorized != tt.want {
				t.Errorf("IsAuthorized = %t, want %t", res.IsAuthorized, tt.want)
			}
		})
	}
}

func TestNewAuthorizer(t *testing.T) {
	t.Run("受け付ける値が 1 つも無ければ、起動を失敗させる", func(t *testing.T) {
		if _, err := newAuthorizer(nil); err == nil {
			t.Error("err = nil, want error")
		}
	})

	t.Run("受け付ける値に空文字があれば、起動を失敗させる", func(t *testing.T) {
		if _, err := newAuthorizer([]string{"current", ""}); err == nil {
			t.Error("err = nil, want error")
		}
	})
}

type fakeParameterStore struct {
	secretsByName map[string]string
}

func (f fakeParameterStore) GetParameters(_ context.Context, params *ssm.GetParametersInput, _ ...func(*ssm.Options)) (*ssm.GetParametersOutput, error) {
	out := &ssm.GetParametersOutput{}
	for _, name := range params.Names {
		secret, found := f.secretsByName[name]
		if !found {
			out.InvalidParameters = append(out.InvalidParameters, name)
			continue
		}
		if !aws.ToBool(params.WithDecryption) {
			secret = "encrypted:" + secret
		}
		out.Parameters = append(out.Parameters, types.Parameter{Name: aws.String(name), Value: aws.String(secret)})
	}
	return out, nil
}

func TestLoadSecrets(t *testing.T) {
	store := fakeParameterStore{secretsByName: map[string]string{"/verify/1": "old", "/verify/2": "new"}}

	t.Run("名指しされたパラメーターの値を、復号した形で読む", func(t *testing.T) {
		got, err := loadSecrets(context.Background(), store, []string{"/verify/1", "/verify/2"})
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(got) != 2 || got[0] != "old" || got[1] != "new" {
			t.Errorf("secrets = %q, want [old new]", got)
		}
	})

	t.Run("見つからないパラメーターが 1 つでもあれば、失敗する", func(t *testing.T) {
		if _, err := loadSecrets(context.Background(), store, []string{"/verify/2", "/verify/3"}); err == nil {
			t.Error("err = nil, want error")
		}
	})
}
