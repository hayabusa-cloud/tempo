# tempo

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/tempo.svg)](https://pkg.go.dev/code.hybscloud.com/tempo)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/tempo/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/tempo)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Benchmarks](https://github.com/hayabusa-cloud/tempo/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/tempo/actions/workflows/benchmarks.yml)

[English](README.md) | [简体中文](README.zh-CN.md) | **Español** | [日本語](README.ja.md) | [Français](README.fr.md)

`tempo` permite modelar contratos temporales en Go.

## Descripción general

Una aplicación puede comunicar que una solicitud ha terminado mientras una operación de E/S aún necesita un búfer prestado. Solo es seguro devolver el búfer cuando la operación deja de usarlo.

En el [ejemplo del búfer](#fin-de-la-solicitud-y-devolución-del-búfer), tanto la solicitud como el préstamo tienen su propio *estado residual*. Este valor de Go representa lo que queda por cumplir del contrato después de cada evento.

`Both` combina los dos estados residuales. Una sola llamada a `Step` aplica el mismo evento a ambos y devuelve un nuevo estado. Con `Observe` se puede consultar cada resultado por separado.

## Instalación

`tempo` requiere Go 1.27 o posterior y no tiene dependencias externas.

```sh
go get code.hybscloud.com/tempo
```

## Fin de la solicitud y devolución del búfer

En [`ExampleBoth`](example_test.go), `request` sigue el progreso de la solicitud de la aplicación y `loan` registra el estado del préstamo del búfer. La secuencia comienza con una petición de cancelación (`cancel`). El siguiente evento (`complete`) marca la solicitud como terminada mientras el préstamo sigue vigente.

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

Cuando `settle` indica que la operación ha dejado de usar el búfer, quien lo tomó prestado puede devolverlo y registrar la devolución con `returnLoan`. La solicitud sigue marcada como terminada. La llamada a `Step` por sí sola nunca libera un búfer real.

### Qué debe conservar el estado

Compare el estado justo antes de `settle` (`done`) con el que le sigue (`settled`). En ambos, `Complete` vale `true` y `Returned` vale `false`. Como `Step` deja intacto su receptor, `ExampleProduct_Step` puede probar `returnLoan` en cada estado de forma independiente.

```go
state := tempo.Both(request{Origin: origin, Deadline: deadline}, loan{})
done := state.Step(cancel).Step(complete)
settled := done.Step(settle)

early := done.Step(returnLoan).Observe().Right
late := settled.Step(returnLoan).Observe().Right
fmt.Println(early.Rejected, early.Returned) // true false
fmt.Println(late.Rejected, late.Returned)   // false true
```

Solo el segundo estado acepta la devolución. Por eso, `loan` debe conservar `Settled` aunque la aplicación solo muestre `Complete` y `Returned`.

En general, dos historiales pueden compartir un estado si producen las mismas observaciones [ahora y después de cualquier secuencia de eventos](docs/semantics.md#histories-and-canonical-state), incluidos los intentos rechazados.

Ejecute ambos ejemplos desde la raíz del repositorio.

```sh
GOWORK=off go test -run '^Example(Both|Product_Step)$' -v .
```

## Definición de un estado residual

Tanto `request` como `loan` implementan [`Residual`](residual.go). Para definir su propio estado residual, elija tipos concretos para el estado `R`, los eventos `E` y las observaciones `O`. El estado debe poder copiarse de forma segura.

```go
type Residual[R Residual[R, E, O], E, O any] interface {
	Observe() O
	Step(E) R
}
```

El contrato define el estado inicial, el significado del valor cero y el tratamiento de los eventos no válidos. También determina qué eventos se admiten, cómo se aplican los plazos y cuándo termina el contrato.

`Step` y `Observe` deben ser totales, deterministas y puros. Ambos métodos deben dejar intactas las entradas y los datos accesibles a través de ellas. Go no puede garantizar estas propiedades. Para que el resultado dependa solo de las entradas, pase las lecturas del reloj y los demás datos externos mediante eventos.

En el ejemplo, cada componente puede procesar el evento recibido a partir de su propio estado. Esa independencia permite que [`Both`](product.go) los combine en un `Product`. Su método `Observe` devuelve un `Pair` con las observaciones en `Left` y `Right`. Use `Parts` para recuperar los estados concretos. Si una transición necesita consultar ambos estados, modélelos como un único estado residual.

## Integración

El [préstamo de un búfer](agents/model-events.md) ilustra las responsabilidades de quien usa el paquete. La API de E/S determina cuándo es seguro devolver el búfer. El código que usa la API asocia cada evento con su operación y gestiona los relojes, la E/S, la planificación, la cancelación y la vida útil de los recursos. Copiar un estado residual no transfiere la propiedad de los recursos.

El [ejemplo de escritura en memoria](https://github.com/hayabusa-cloud/takt/blob/v0.3.0/write_session_example_test.go) muestra cómo tomar una decisión a partir de dos observaciones. Con `Both` se determina si el socket admite escrituras y si el otro extremo las permite. Antes de que `takt` ejecute la operación pendiente de `kont`, `cove.CheckSuspension` comprueba ambas condiciones.

Tras escribir `"pi"` de `"ping"` en el búfer, el emisor recibe `iox.ErrWouldBlock` y conserva la suspensión y la posición de escritura. Cuando el socket vuelve a admitir escrituras, el otro extremo ya ha revocado el permiso. El emisor espera una nueva autorización para escribir `"ng"`.

Un protocolo también puede distinguir entre el progreso local y la respuesta del otro extremo. Un [envío correcto en `sess`](https://github.com/hayabusa-cloud/sess/blob/v0.2.1/README.md#send-and-receive) pone el mensaje en la cola. Si el protocolo exige una confirmación tras procesar el mensaje, registre la llegada de esa confirmación como un evento independiente.

## Verificación

```sh
GOWORK=off go test -timeout 120s -race ./...
```

Consulte las [comprobaciones del repositorio](docs/verification.md) para ejecutar las pruebas de Go y verificar los modelos TLA+, las demostraciones en Lean y los certificados. La insignia de cobertura corresponde al paquete Go de la raíz del módulo.

## Coste

`Product` almacena los estados concretos sin reservar memoria dinámica adicional. El coste de las asignaciones de memoria y las copias depende de los componentes. El código compilado puede conservar llamadas genéricas.

En bucles de ejecución frecuente, puede usar `Parts` para recuperar los estados concretos, llamar directamente a `Step` en cada uno y reconstruir el producto con `Both`. Respete el orden de los eventos y todos los puntos de observación. La sección sobre [ejecución con tipos concretos](docs/semantics.md#concrete-execution) trata el escape de punteros e incluye otras pruebas de rendimiento.

Compare las versiones compuesta y directa en las mismas condiciones.

```sh
GOWORK=off GOMAXPROCS=1 go test -timeout 120s -run '^$' -bench '^Benchmark(Direct|Product)$' -benchmem -benchtime=100ms -count=10 -cpu=1 .
```

El [flujo de trabajo de las pruebas de rendimiento](.github/workflows/benchmarks.yml) publica los datos del entorno y diez muestras por carga de trabajo en el resumen de la tarea y en un artefacto. La insignia indica que la recogida de datos se completó correctamente. El flujo no fija ningún umbral de rendimiento.

## Licencia

MIT. Copyright ©2026 Robin He and Hayabusa Cloud Co., Ltd. Consulte [LICENSE](LICENSE).
