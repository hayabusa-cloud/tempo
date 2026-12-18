# tempo

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/tempo.svg)](https://pkg.go.dev/code.hybscloud.com/tempo)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/tempo/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/tempo)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Benchmarks](https://github.com/hayabusa-cloud/tempo/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/tempo/actions/workflows/benchmarks.yml)

[English](README.md) | [简体中文](README.zh-CN.md) | [Español](README.es.md) | [日本語](README.ja.md) | **Français**

`tempo` permet de modéliser des contrats temporels en Go.

## Vue d’ensemble

Une application peut signaler la fin d’une requête alors qu’une opération d’E/S a encore besoin d’un tampon emprunté. L’emprunteur peut rendre le tampon en toute sécurité dès que l’opération a fini de l’utiliser.

Dans l’[exemple du tampon](#fin-de-la-requête-et-restitution-du-tampon), la requête et le prêt ont chacun leur propre *état résiduel*. Cette valeur Go représente ce que le contrat exige encore après chaque événement.

`Both` associe les deux états résiduels. Un seul appel à `Step` applique un événement aux deux et renvoie un nouvel état. L’appelant peut alors consulter les deux résultats séparément avec `Observe`.

## Installation

`tempo` nécessite Go 1.27 ou une version ultérieure et n’a pas de dépendances externes.

```sh
go get code.hybscloud.com/tempo
```

## Fin de la requête et restitution du tampon

Dans [`ExampleBoth`](example_test.go), `request` suit la requête de l’application et `loan` suit le prêt du tampon. La séquence commence par une demande d’annulation (`cancel`). L’événement suivant (`complete`) marque la requête comme terminée alors que le tampon est toujours en prêt.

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

Dès que `settle` indique que l’opération a cessé d’utiliser le tampon, l’emprunteur peut le rendre et enregistrer la restitution avec `returnLoan`. La requête reste marquée comme terminée. Un appel à `Step` ne libère jamais de tampon réel.

### Informations à conserver dans l’état

Comparez l’état juste avant `settle` (`done`) à celui qui le suit (`settled`). Dans les deux cas, `Complete` vaut `true` et `Returned` vaut `false`. Comme `Step` laisse son récepteur intact, `ExampleProduct_Step` peut appliquer `returnLoan` indépendamment à chacun des deux états.

```go
state := tempo.Both(request{Origin: origin, Deadline: deadline}, loan{})
done := state.Step(cancel).Step(complete)
settled := done.Step(settle)

early := done.Step(returnLoan).Observe().Right
late := settled.Step(returnLoan).Observe().Right
fmt.Println(early.Rejected, early.Returned) // true false
fmt.Println(late.Rejected, late.Returned)   // false true
```

Seul le second état accepte la restitution. Il faut donc conserver `Settled` dans `loan` même si l’application n’affiche que `Complete` et `Returned`.

Plus généralement, deux historiques peuvent partager un même état s’ils donnent les mêmes observations [maintenant et après toute suite d’événements](docs/semantics.md#histories-and-canonical-state), y compris les tentatives rejetées.

Exécutez les deux exemples à la racine du dépôt.

```sh
GOWORK=off go test -run '^Example(Both|Product_Step)$' -v .
```

## Définir un état résiduel

Les types `request` et `loan` implémentent tous deux [`Residual`](residual.go). Pour définir votre propre état résiduel, choisissez des types concrets pour l’état `R`, les événements `E` et les observations `O`. L’état doit pouvoir être copié sans risque.

```go
type Residual[R Residual[R, E, O], E, O any] interface {
	Observe() O
	Step(E) R
}
```

Le contrat définit l’état initial, le sens de la valeur zéro et le traitement des événements invalides. Il précise aussi quels événements sont admis, comment s’appliquent les échéances et quand le contrat prend fin.

`Step` et `Observe` doivent être des fonctions totales, déterministes et pures. Ces deux méthodes doivent laisser intactes les entrées et les données accessibles par leur intermédiaire. Go ne peut pas garantir ces propriétés. Pour que le résultat dépende uniquement des entrées, transmettez les relevés d’horloge et les autres données externes sous forme d’événements.

Dans l’exemple, chaque composant peut traiter l’événement reçu à partir de son propre état. Cette indépendance permet à [`Both`](product.go) de les associer dans un `Product`. Sa méthode `Observe` renvoie un `Pair` dont les champs `Left` et `Right` contiennent les deux observations. Utilisez `Parts` pour retrouver les états concrets. Si une transition doit consulter les deux états, regroupez-les dans un seul état résiduel.

## Intégration

Le [prêt d’un tampon](agents/model-events.md) illustre le rôle de l’appelant. L’API d’E/S détermine à quel moment on peut rendre le tampon sans risque. L’appelant associe chaque événement à son opération et gère les horloges, les E/S, l’ordonnancement, l’annulation et la durée de vie des ressources. La copie d’un état résiduel ne transfère pas la propriété des ressources.

L’[exemple d’écriture en mémoire](https://github.com/hayabusa-cloud/takt/blob/v0.3.0/write_session_example_test.go) montre comment prendre une décision à partir de deux observations. `Both` permet de suivre la disponibilité de la socket en écriture et l’autorisation accordée par le pair. Avant que `takt` ne lance l’opération `kont` en attente, `cove.CheckSuspension` vérifie ces deux conditions.

Après avoir écrit les deux premiers octets de `"ping"`, soit `"pi"`, dans le tampon, l’émetteur reçoit `iox.ErrWouldBlock` et conserve la suspension et la position d’écriture. Quand la socket redevient disponible, le pair a révoqué son autorisation. L’émetteur attend une nouvelle autorisation pour écrire `"ng"`.

Un protocole peut également distinguer la progression locale de la réponse du pair. Un [envoi réussi avec `sess`](https://github.com/hayabusa-cloud/sess/blob/v0.2.1/README.md#send-and-receive) place le message dans la file d’attente. Si le protocole exige que le pair confirme le traitement du message, enregistrez la réception de cette confirmation comme un événement distinct.

## Vérification

```sh
GOWORK=off go test -timeout 120s -race ./...
```

Les [procédures de vérification du dépôt](docs/verification.md) décrivent les tests Go, les modèles TLA+, les preuves Lean et les certificats. Le badge de couverture concerne le paquet Go à la racine du module.

## Coût

`Product` stocke les états concrets sans allouer lui-même de mémoire dynamique. Les allocations et les copies dépendent des composants. Des appels génériques peuvent subsister dans le code compilé.

Dans une boucle très sollicitée, vous pouvez récupérer les états concrets avec `Parts`, appeler directement `Step` sur chacun et reconstituer le produit avec `Both`. Préservez l’ordre des événements et chaque point d’observation. La section sur l’[exécution avec des types concrets](docs/semantics.md#concrete-execution) aborde l’échappement des pointeurs et présente d’autres mesures de performance.

Comparez les versions composée et directe dans les mêmes conditions.

```sh
GOWORK=off GOMAXPROCS=1 go test -timeout 120s -run '^$' -bench '^Benchmark(Direct|Product)$' -benchmem -benchtime=100ms -count=10 -cpu=1 .
```

Le [workflow de mesure des performances](.github/workflows/benchmarks.yml) publie les caractéristiques de l’environnement et dix échantillons par charge de travail dans le résumé de la tâche et dans un artefact. Le badge indique que la collecte a réussi. Le workflow ne fixe aucun seuil de performance.

## Licence

MIT. Copyright ©2026 Robin He and Hayabusa Cloud Co., Ltd. Voir [LICENSE](LICENSE).
