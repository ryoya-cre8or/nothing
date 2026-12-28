package main

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

type fakeTable struct {
	item map[string]types.AttributeValue
	err  error
	got  *dynamodb.GetItemInput
}

func (f *fakeTable) GetItem(_ context.Context, in *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	f.got = in
	return &dynamodb.GetItemOutput{Item: f.item}, f.err
}

func TestTableTotal(t *testing.T) {
	t.Run("累計の項目がまだ無いとき、累計額は 0", func(t *testing.T) {
		got, err := tableTotal{db: &fakeTable{}, table: "nothing-main"}.TotalAmountJPY(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if got != 0 {
			t.Errorf("total = %d, want 0", got)
		}
	})

	t.Run("累計の項目があるとき、そこに書かれた額が累計額", func(t *testing.T) {
		table := &fakeTable{item: map[string]types.AttributeValue{
			"amount_jpy": &types.AttributeValueMemberN{Value: "11100"},
		}}
		got, err := tableTotal{db: table, table: "nothing-main"}.TotalAmountJPY(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if got != 11100 {
			t.Errorf("total = %d, want 11100", got)
		}
	})

	t.Run("渡されたテーブルから、累計の項目 1 つだけを読む", func(t *testing.T) {
		table := &fakeTable{}
		if _, err := (tableTotal{db: table, table: "nothing-main"}).TotalAmountJPY(context.Background()); err != nil {
			t.Fatalf("err = %v", err)
		}
		if got := *table.got.TableName; got != "nothing-main" {
			t.Errorf("TableName = %q, want nothing-main", got)
		}
		for _, name := range []string{"pk", "sk"} {
			key, ok := table.got.Key[name].(*types.AttributeValueMemberS)
			if !ok || key.Value != "TOTAL" {
				t.Errorf("Key[%s] = %v, want TOTAL", name, table.got.Key[name])
			}
		}
	})

	t.Run("累計の項目の額が数でないとき、0 にせず失敗する", func(t *testing.T) {
		table := &fakeTable{item: map[string]types.AttributeValue{
			"amount_jpy": &types.AttributeValueMemberS{Value: "11100"},
		}}
		if _, err := (tableTotal{db: table, table: "nothing-main"}).TotalAmountJPY(context.Background()); err == nil {
			t.Fatal("err = nil, want error")
		}
	})

	t.Run("テーブルを読めないとき、失敗する", func(t *testing.T) {
		table := &fakeTable{err: errors.New("unreachable")}
		if _, err := (tableTotal{db: table, table: "nothing-main"}).TotalAmountJPY(context.Background()); err == nil {
			t.Fatal("err = nil, want error")
		}
	})
}
