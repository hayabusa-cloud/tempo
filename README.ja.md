# tempo

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/tempo.svg)](https://pkg.go.dev/code.hybscloud.com/tempo)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/tempo/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/tempo)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Benchmarks](https://github.com/hayabusa-cloud/tempo/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/tempo/actions/workflows/benchmarks.yml)

[English](README.md) | [简体中文](README.zh-CN.md) | [Español](README.es.md) | **日本語** | [Français](README.fr.md)

`tempo` は、時間的な契約を Go で表現するパッケージです。

## 概要

アプリケーションがリクエストの完了を通知した後も、I/O 操作が借りたバッファを使い続けることがあります。バッファを安全に返却できるのは、I/O 操作がその使用を終えてからです。

[バッファの例](#リクエストの完了とバッファの返却)では、リクエストとバッファの借用について、それぞれの*残余状態*（residual）を保持します。残余状態は、イベントを処理した時点で契約上どのような義務が残っているかを表す Go の値です。

二つの残余状態を `Both` で組み合わせると、`Step` を一度呼ぶだけで両方に同じイベントを適用し、新しい状態を得られます。`Observe` でそれぞれの結果を確認できます。

## インストール

`tempo` には Go 1.27 以降が必要です。外部依存はありません。

```sh
go get code.hybscloud.com/tempo
```

## リクエストの完了とバッファの返却

[`ExampleBoth`](example_test.go) では、`request` でアプリケーションのリクエストを、`loan` でバッファの借用状況を追跡します。最初のイベント `cancel` はキャンセルの要求を記録します。次の `complete` でリクエストは完了しますが、バッファはまだ借りたままです。

```go
state := tempo.Both(request{Origin: origin, Deadline: deadline}, loan{})
state = state.Step(cancel)
state = state.Step(complete)
o := state.Observe()
fmt.Println(o.Left.Complete, o.Right.Returned) // true false

state = state.Step(settle)
state = state.Step(returnLoan)
o = state.Observe()
fmt.Println(o.Left.Complete, o.Right.Returned) // true true
```

`settle` は、I/O 操作がバッファの使用を終えたことを表します。借り手はここでバッファを返却し、その事実を `returnLoan` で記録できます。その間もリクエストは完了したままです。`Step` 自体が実際のバッファを解放することはありません。

### 状態に残す情報

`settle` の直前の状態 `done` と直後の状態 `settled` を比べてみます。どちらも `Complete` は `true`、`Returned` は `false` です。`Step` はレシーバーを変更しないので、`ExampleProduct_Step` ではそれぞれの状態から独立に `returnLoan` を試せます。

```go
state := tempo.Both(request{Origin: origin, Deadline: deadline}, loan{})
done := state.Step(cancel).Step(complete)
settled := done.Step(settle)

early := done.Step(returnLoan).Observe().Right
late := settled.Step(returnLoan).Observe().Right
fmt.Println(early.Rejected, early.Returned) // true false
fmt.Println(late.Rejected, late.Returned)   // false true
```

返却を受け付けるのは後者だけです。そのため、アプリケーションが表示するのは `Complete` と `Returned` だけでも、`loan` には `Settled` を残す必要があります。

一般に、二つの履歴を同じ状態で表せるのは、[現在も、どんなイベント列を処理した後も](docs/semantics.md#histories-and-canonical-state)観測値が一致する場合です。拒否される操作も比較に含めます。

リポジトリのルートで次のコマンドを実行すると、両方の例を確認できます。

```sh
GOWORK=off go test -run '^Example(Both|Product_Step)$' -v .
```

## 残余状態の定義

`request` と `loan` はどちらも [`Residual`](residual.go) を実装しています。独自の残余状態を定義するには、状態 `R`、イベント `E`、観測値 `O` の具体型を選びます。状態には安全にコピーできる型を使います。

```go
type Residual[R Residual[R, E, O], E, O any] interface {
	Observe() O
	Step(E) R
}
```

初期状態、ゼロ値の意味、無効なイベントの扱いを契約で定めます。どのイベントを受け入れるか、期限をどう扱うか、いつ契約が終了するかも契約で決まります。

`Step` と `Observe` はどちらも、定義域のすべての入力に対して結果を返す決定的で純粋な関数でなければなりません。入力もその参照先も変更しません。Go の型だけではこれらの性質を保証できません。結果が入力だけで決まるように、時刻などの外部情報はイベントで渡します。

この例では、各要素が自身の状態だけで受け取ったイベントを処理できるため、[`Both`](product.go) で二つを組み合わせて `Product` を作れます。`Observe` が返す `Pair` の `Left` と `Right` に各要素の観測値が入ります。`Parts` を使うと、各要素の状態を具体型のまま取り出せます。一つの遷移が両方の状態を必要とする場合は、二つをまとめて一つの残余状態として定義します。

## 連携

[バッファの借用](agents/model-events.md)を例に、呼び出し側の役割を考えます。バッファを安全に返却できる時点は I/O API の契約で決まります。呼び出し側はイベントを対応する操作に結び付け、時計、I/O、スケジューリング、キャンセル、リソースの寿命を管理します。残余状態をコピーしても所有権は移りません。

[メモリ上で書き込みを模擬する例](https://github.com/hayabusa-cloud/takt/blob/v0.3.0/write_session_example_test.go)では、呼び出し側が二つの観測値から書き込みの可否を判断します。`Both` で追跡するのは、ソケットが書き込み可能か、相手が書き込みを許可しているかの二点です。`takt` が保留中の `kont` の操作を実行に移す前に、`cove.CheckSuspension` が両方の条件を確認します。

`"ping"` のうち `"pi"` をバッファに書き込んだところで `iox.ErrWouldBlock` が返り、書き込み側は中断中の計算と書き込み位置を保持します。ソケットが再び書き込み可能になった時点では、相手が許可を取り消しています。再び許可が下りてから `"ng"` を書き込みます。

プロトコルでも、手元での処理の進み具合と相手の応答を分けて扱えます。[`sess` で送信が成功する](https://github.com/hayabusa-cloud/sess/blob/v0.2.1/README.md#send-and-receive)と、メッセージがキューに入ります。相手が処理後に確認応答を返す取り決めなら、その応答の受信を別のイベントとして記録します。

## 検証

```sh
GOWORK=off go test -timeout 120s -race ./...
```

Go のテスト、TLA+ モデル、Lean 証明、証明書の検査については、[リポジトリの検証手順](docs/verification.md)を参照してください。カバレッジバッジはルートの Go パッケージのテストカバレッジを示します。

## コスト

`Product` は各要素の状態を具体型のまま保持し、それ自体は動的な記憶領域を追加しません。メモリの割り当てとコピーのコストは各要素の実装に依存し、コンパイル後もジェネリックな呼び出しが残る場合があります。

ホットループでは `Parts` で各状態を取り出して直接 `Step` を呼び、`Both` で積を再構成できます。イベントの順序と観測のタイミングをすべて保ってください。[具体的な実行](docs/semantics.md#concrete-execution)ではポインターのエスケープと追加のベンチマークを扱います。

同じ条件で合成した実装と直接記述した実装を比較します。

```sh
GOWORK=off GOMAXPROCS=1 go test -timeout 120s -run '^$' -bench '^Benchmark(Direct|Product)$' -benchmem -benchtime=100ms -count=10 -cpu=1 .
```

[ベンチマークワークフロー](.github/workflows/benchmarks.yml)は、実行環境と各ワークロードのサンプル十件をジョブの概要と成果物に掲載します。バッジは測定の成功を示します。性能のしきい値は設けていません。

## ライセンス

MIT。Copyright ©2026 Robin He and Hayabusa Cloud Co., Ltd. [LICENSE](LICENSE) を参照してください。
