# site-obs

Site observability. The code is the documentation.

## Objectives

Full o11y suite, traces and events are the source of truth, logs are adjacent to diagnose one offs.
P99, P95, P90, P75 and P50 will be the core signals.
Traces will encompass the whole application flow.

## Core Learning Objectives

- gRPC
- more indepth production grade o11y, alerting via discord and email
- GraphQL (later)
- Outbox pattern properly

## Human written parts

- Core Domain, i.e. grpc and graphql contracts
- signals -> as in what gets attention in dashboards
- outbox core
- wiring of modules, ai should leave them open and broken so it's possible to fix it

## AI Boilerplate

- Project structure
- Docker compose and multi stage isolated user docker image
- Connection to databases, services and o11y plumbing, as in creating connectors with OptionPatter (With... in go)

## Core Directives

- contract first, will be using deterministic code generation whenever possible, which entails, but not restricted to:
- oapi-codegen
- sqlc
- similars of same nature that produce the expected, determinisitc outcome
- strict linter and heavy cicd
- no mocks
- testcontainers
- Dead simple, no cleaver tricks
- Boring
- test should be black boxed whenever possible, which means _test packages
- interfaces and contracts should be simple and discovered

## Domain

### Message

rought sketch of the message that will transit:

```
type Event {
    ID string ULID or UUID v7 (the one that is sortable)
    IncomingTimestamp timestamp
    ExitTimestamp timestamp
    Operation enum of operations, needs generation of sample data
    UserID UUID
    Amount int -> Money, we use int or some similar convention
}

enum Operations {
    Deposit
    Withdraw
    Send
    Lock
}

```
