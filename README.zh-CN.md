# tempo

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/tempo.svg)](https://pkg.go.dev/code.hybscloud.com/tempo)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/tempo/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/tempo)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Benchmarks](https://github.com/hayabusa-cloud/tempo/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/tempo/actions/workflows/benchmarks.yml)

[English](README.md) | **简体中文** | [Español](README.es.md) | [日本語](README.ja.md) | [Français](README.fr.md)

`tempo` 用于在 Go 中描述时序契约。

## 概览

当应用报告请求已完成时，底层 I/O 操作可能还在使用借来的缓冲区。借用方要等到操作不再使用缓冲区，才能安全地归还它。

在[缓冲区示例](#请求完成与缓冲区归还)中，请求和缓冲区的借用各有自己的*残余状态*（residual）。它是一个 Go 值，记录每个事件发生后，契约中还有哪些要求尚未满足。

用 `Both` 把两个残余状态组合起来，只需调用一次 `Step`，就能让两者处理同一个事件并得到新的组合状态。随后调用 `Observe`，即可分别查看两个结果。

## 安装

`tempo` 需要 Go 1.27 或更高版本，没有外部依赖。

```sh
go get code.hybscloud.com/tempo
```

## 请求完成与缓冲区归还

在 [`ExampleBoth`](example_test.go) 中，`request` 跟踪应用层请求，`loan` 跟踪缓冲区的借用情况。第一个事件 `cancel` 记录了取消请求。下一个事件 `complete` 表示应用层请求已完成，此时缓冲区仍未归还。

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

`settle` 表示 I/O 操作已停止使用缓冲区。借用方现在可以归还缓冲区，再用 `returnLoan` 记录这次归还。其间，请求一直处于完成状态。`Step` 本身不会释放实际的缓冲区。

### 状态中需要保留的信息

比较 `settle` 发生前的状态 `done` 和发生后的状态 `settled`。两者的 `Complete` 都是 `true`，`Returned` 都是 `false`。由于 `Step` 不改变接收者，`ExampleProduct_Step` 可以分别从这两个状态出发，尝试同一个 `returnLoan` 事件。

```go
state := tempo.Both(request{Origin: origin, Deadline: deadline}, loan{})
done := state.Step(cancel).Step(complete)
settled := done.Step(settle)

early := done.Step(returnLoan).Observe().Right
late := settled.Step(returnLoan).Observe().Right
fmt.Println(early.Rejected, early.Returned) // true false
fmt.Println(late.Rejected, late.Returned)   // false true
```

只有后一个状态接受归还。因此，即使应用只显示 `Complete` 和 `Returned`，`loan` 仍需保留 `Settled`。

一般而言，两段历史如果[在当前以及任意后续事件序列之后](docs/semantics.md#histories-and-canonical-state)都给出相同的观察结果，就可以用同一个状态表示。比较时也要考虑被拒绝的尝试。

在仓库根目录运行这两个示例。

```sh
GOWORK=off go test -run '^Example(Both|Product_Step)$' -v .
```

## 定义残余状态

`request` 和 `loan` 都实现了 [`Residual`](residual.go) 接口。要定义自己的残余状态，先为状态 `R`、事件 `E` 和观察结果 `O` 选择具体类型。状态必须能安全复制。

```go
type Residual[R Residual[R, E, O], E, O any] interface {
	Observe() O
	Step(E) R
}
```

契约规定初始状态、零值的含义以及无效事件的处理方式，也决定哪些事件可以接受、截止时间如何生效以及契约何时终止。

`Step` 和 `Observe` 都必须是纯函数，对定义域内的所有输入都有确定的结果。两个方法都不能修改输入及通过输入可访问的数据。Go 无法强制保证这些性质。将时钟读数等外部信息通过事件传入，让结果只取决于输入。

在示例中，每个分量只需自身状态就能处理传入的事件，因此可以用 [`Both`](product.go) 将它们组合成一个 `Product`。调用 `Observe` 得到一个 `Pair`，其中 `Left` 和 `Right` 分别保存两个分量的观察结果。调用 `Parts` 可以取出两个分量的具体状态。如果某个转换需要同时读取两个状态，就将两者作为一个残余状态来建模。

## 集成

以[借用缓冲区](agents/model-events.md)为例，何时可以安全归还缓冲区取决于 I/O 接口的约定。调用方负责将事件与操作匹配，并管理时钟、I/O、调度、取消和资源生命周期。复制残余状态不会转移所有权。

[内存写入示例](https://github.com/hayabusa-cloud/takt/blob/v0.3.0/write_session_example_test.go)展示了调用方如何根据两个观察结果做出一个决定。`Both` 分别跟踪套接字是否可写、对端是否允许写入。在 `takt` 分派挂起的 `kont` 操作之前，`cove.CheckSuspension` 会检查这两个条件。

写入方将 `"ping"` 的前两个字节 `"pi"` 写入缓冲区后收到 `iox.ErrWouldBlock`，于是保留挂起的计算和写入偏移量。套接字再次可写时，对端已撤销许可。写入方等到对端重新授权后才写入 `"ng"`。

在协议中，也可以分别跟踪本地进度和对端的响应。[`sess` 发送成功](https://github.com/hayabusa-cloud/sess/blob/v0.2.1/README.md#send-and-receive)表示消息已入队。如果协议要求对端在处理完消息后发回确认，就把收到确认作为一个独立事件来记录。

## 验证

```sh
GOWORK=off go test -timeout 120s -race ./...
```

[仓库验证指南](docs/verification.md)介绍了 Go 测试、TLA+ 模型、Lean 证明和证书检查。覆盖率徽章显示根目录 Go 包的测试覆盖率。

## 开销

`Product` 直接保存各分量的具体状态，自身不引入动态存储。内存分配和复制开销取决于各分量的实现，编译后的代码中仍可能保留泛型调用。

在热点循环中，可以用 `Parts` 取出具体状态，直接调用各自的 `Step`，再用 `Both` 重建组合状态。保持事件顺序和所有观察时点不变。[具体执行](docs/semantics.md#concrete-execution)介绍了指针逃逸和其他基准测试。

在相同条件下比较组合实现与直接实现。

```sh
GOWORK=off GOMAXPROCS=1 go test -timeout 120s -run '^$' -bench '^Benchmark(Direct|Product)$' -benchmem -benchtime=100ms -count=10 -cpu=1 .
```

[基准测试工作流](.github/workflows/benchmarks.yml)在任务摘要和构件中发布运行环境信息及每种工作负载的十个样本。徽章表示采集成功。工作流不设性能阈值。

## 许可证

MIT。Copyright ©2026 Robin He and Hayabusa Cloud Co., Ltd. 参见 [LICENSE](LICENSE)。
