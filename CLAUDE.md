# NOTHING

- 返答は日本語。
- 公開リポジトリ。AWS アカウントの番号（12 桁）をコード・設定・コミット・PR のどこにも書かない。
- terraform は Claude が実行しない。`infra/bootstrap` は人が手元で apply し、`infra/app` は main へのマージ後に GitHub Actions が承認つきで apply する。反映の承認も人が行う。
- 確認は `make test`、ビルドは `make build`。
- コードコメントは Why not だけ。
- コミットは Conventional Commits、ブランチは `feature/` `fix/` `chore/` で始める。コミットと PR は指示があってから。
- `gh` は `unset GITHUB_TOKEN` してから使う。
