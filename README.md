# NOTHING

この先には何もない。

払って得られるのは、もっと払う権利だけのサブスクリプションです。

## 構成

| 場所 | 中身 |
| --- | --- |
| `cmd/api` | API 用の Lambda |
| `cmd/authorizer` | API の手前で呼び出し元を確かめる Lambda オーソライザー |
| `cmd/webhook` | Stripe の Webhook を受け、署名を確かめてキューに入れる Lambda |
| `cmd/worker` | キューから Stripe の通知を取り出し、支払いを台帳に記録する Lambda |
| `web` | 画面のファイル |
| `.github/workflows` | CI |

## 開発

```bash
make test
```

```bash
make test-with-db
```

`make test-with-db` は、DynamoDB Local を Docker で起動し、DynamoDB に書き込むテストも回します。`make test` は、それらを飛ばします。

```bash
make build
```

`make build` は、Lambda の `provided.al2023` と arm64 向けの実行ファイルを `dist/` に出します。
