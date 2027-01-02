package stripewebhook

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
)

const secretParameterName = "/nothing/stripe/webhook-signing-secret"

type parameterStore struct {
	value string
	err   error

	reads     int
	readNames []string
	decrypted []bool
}

func (s *parameterStore) GetParameter(_ context.Context, params *ssm.GetParameterInput, _ ...func(*ssm.Options)) (*ssm.GetParameterOutput, error) {
	s.reads++
	s.readNames = append(s.readNames, aws.ToString(params.Name))
	s.decrypted = append(s.decrypted, aws.ToBool(params.WithDecryption))
	if s.err != nil {
		return nil, s.err
	}
	return &ssm.GetParameterOutput{Parameter: &types.Parameter{Value: aws.String(s.value)}}, nil
}

type clock struct {
	at time.Time
}

func (c *clock) now() time.Time {
	return c.at
}

func (c *clock) advance(d time.Duration) {
	c.at = c.at.Add(d)
}

func newTestVerifier(store *parameterStore) (*Verifier, *clock) {
	c := &clock{at: time.Now()}
	v := NewVerifier(store, secretParameterName)
	v.now = c.now
	return v, c
}

func TestVerifierSignedBody(t *testing.T) {
	ctx := context.Background()

	t.Run("Parameter Store に置かれた秘密で署名を確かめ、本文を返す", func(t *testing.T) {
		store := &parameterStore{value: secret}
		v, _ := newTestVerifier(store)

		body, err := v.SignedBody(ctx, signedBy(t, secret, time.Now()))
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if !bytes.Equal(body, payload) {
			t.Errorf("body = %s, want %s", body, payload)
		}
		if store.readNames[0] != secretParameterName || !store.decrypted[0] {
			t.Errorf("read %q (decrypted = %t), want %q decrypted", store.readNames[0], store.decrypted[0], secretParameterName)
		}
	})

	t.Run("秘密を読むのは最初の 1 回だけで、あとは手元の値を使う", func(t *testing.T) {
		store := &parameterStore{value: secret}
		v, _ := newTestVerifier(store)

		for range 3 {
			if _, err := v.SignedBody(ctx, signedBy(t, secret, time.Now())); err != nil {
				t.Fatalf("err = %v", err)
			}
		}
		if store.reads != 1 {
			t.Errorf("reads = %d, want 1", store.reads)
		}
	})

	t.Run("秘密が入れ替わっていたら、読み直して新しい秘密の署名を通す", func(t *testing.T) {
		store := &parameterStore{value: "whsec_old"}
		v, c := newTestVerifier(store)
		if _, err := v.SignedBody(ctx, signedBy(t, "whsec_old", time.Now())); err != nil {
			t.Fatalf("err = %v", err)
		}

		store.value = "whsec_new"
		c.advance(minReloadInterval)

		body, err := v.SignedBody(ctx, signedBy(t, "whsec_new", time.Now()))
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if !bytes.Equal(body, payload) {
			t.Errorf("body = %s, want %s", body, payload)
		}
	})

	t.Run("読んでから 5 分たつまでは、検証に落ちても読み直さない", func(t *testing.T) {
		store := &parameterStore{value: secret}
		v, c := newTestVerifier(store)
		c.advance(minReloadInterval - time.Second)

		for range 3 {
			if _, err := v.SignedBody(ctx, signedBy(t, "whsec_forged", time.Now())); !errors.Is(err, ErrUnverified) {
				t.Fatalf("err = %v, want ErrUnverified", err)
			}
		}
		if store.reads != 1 {
			t.Errorf("reads = %d, want 1", store.reads)
		}
	})

	t.Run("読み直しても合わない署名は拒み、次の読み直しまでまた 5 分あける", func(t *testing.T) {
		store := &parameterStore{value: secret}
		v, c := newTestVerifier(store)
		if _, err := v.SignedBody(ctx, signedBy(t, secret, time.Now())); err != nil {
			t.Fatalf("err = %v", err)
		}
		c.advance(minReloadInterval)

		for range 3 {
			if _, err := v.SignedBody(ctx, signedBy(t, "whsec_forged", time.Now())); !errors.Is(err, ErrUnverified) {
				t.Fatalf("err = %v, want ErrUnverified", err)
			}
		}
		if store.reads != 2 {
			t.Errorf("reads = %d, want 2", store.reads)
		}
	})

	t.Run("秘密を読めないときは、検証の失敗とは別の失敗にする", func(t *testing.T) {
		v, _ := newTestVerifier(&parameterStore{err: errors.New("parameter store is down")})

		_, err := v.SignedBody(ctx, signedBy(t, secret, time.Now()))
		if err == nil || errors.Is(err, ErrUnverified) {
			t.Errorf("err = %v, want an error other than ErrUnverified", err)
		}
	})

	t.Run("秘密を読めなかったあとでも、読めるようになれば通す", func(t *testing.T) {
		store := &parameterStore{err: errors.New("parameter store is down")}
		v, _ := newTestVerifier(store)
		if _, err := v.SignedBody(ctx, signedBy(t, secret, time.Now())); err == nil {
			t.Fatal("err = nil, want error")
		}

		store.value, store.err = secret, nil

		if _, err := v.SignedBody(ctx, signedBy(t, secret, time.Now())); err != nil {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("置かれた秘密が空なら、空の鍵での署名も通さない", func(t *testing.T) {
		v, _ := newTestVerifier(&parameterStore{value: ""})

		_, err := v.SignedBody(ctx, signedBy(t, "", time.Now()))
		if err == nil || errors.Is(err, ErrUnverified) {
			t.Errorf("err = %v, want an error other than ErrUnverified", err)
		}
	})
}
