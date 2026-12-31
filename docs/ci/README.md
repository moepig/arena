# Arena の継続的インテグレーション

[CI ワークフロー](../../.github/workflows/test.yml) は、通常の変更と依存更新に対してビルド、静的解析、単体テスト、結合テストを実行する。

## リポジトリ内の起動条件

pull_request と main への push で test ジョブが起動する。[Renovate](../../renovate.json) の更新 PR にも同じ検査を適用する。自動マージの必須チェック名は test である。

## 他リポジトリとの関係

Arena には他リポジトリから起動する release.yml や、workflow_call で再利用するワークフローはない。依存更新の PR をマージすると main で CI が再度動く。CI からタグの作成、GitHub Release の公開、AWS へのデプロイは行わない。

## test ジョブの内容

Ubuntu ランナーに [go.mod](../../go.mod) で指定した Go を用意する。GITHUB_TOKEN の権限は contents の読み取りに限定する。

| 順序 | コマンド | 検証する内容 |
| --- | --- | --- |
| 1 | make build | 全パッケージのビルド |
| 2 | go vet ./... | 静的解析 |
| 3 | go test -race -v ./... | 単体テストと競合検出 |
| 4 | GOFLAGS=-v make test-integration | integration ビルドタグを有効にした結合テストと競合検出 |

テストの各ステップではコマンドの成功に加え、ログに成功したテストが 1 件以上あることを確認する。テストの選択条件が変わり、実行件数が 0 件になった場合も検出できる。

## 結合テストを再現する

Docker を起動してリポジトリのルートで実行する。

```bash
GOFLAGS=-v make test-integration
```

[テスト環境](../../test/integration/harness_test.go) は Testcontainers で DynamoDB Local、Valkey、Floci を起動する。事前に Docker Compose でサービスを立ち上げる必要はない。[ECS のテスト](../../test/integration/controller_test.go) は Floci に VPC、サブネット、セキュリティグループを作り、返された ID でタスクを起動する。コンテナの起動に失敗した場合は Docker ソケットとイメージの取得状況を確認する。

開発時に行う追加の検査は [開発ワークフロー](../development/workflow.md) を参照する。
