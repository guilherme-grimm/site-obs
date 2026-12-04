# 0003 — Message bus: NATS JetStream

**Status:** Accepted

## Context

Topology: **k6 → gRPC edge (3 replicas, publishers) → bus → consumers (2
replicas)**. The central demo is "kill the consumer mid-burst, watch the bus
absorb the backlog, watch it drain when the pod returns". Core NATS is
at-most-once: with no subscriber, messages are dropped. That kills the demo.

## Decision

- **NATS with JetStream**, single server, **file storage** on a local-path PVC.
- One stream, `INGEST`, subjects `ingest.>`.
  - Retention: **WorkQueue**: a message is deleted once acked, so stream
    message count *is* queue depth, the number the dashboards and (later)
    KEDA scale on.
  - Bounded: `max_bytes` and `max_age` set so a stuck consumer can't fill the
    disk. Exact values decided in the edge chunk.
  - Dedup window enabled; edge sets `Nats-Msg-Id` so retried publishes don't
    double-count.
- One **durable pull consumer** shared by the consumer replicas, **explicit
  ack**, finite `ack_wait` and `max_ack_pending`. Unacked messages from a
  killed pod are redelivered after `ack_wait`, which is visible on the graphs.
- **Trace context crosses the bus in message headers** (W3C `traceparent`
  injected by the edge, extracted by the consumer via the OTel propagator), so
  one trace spans edge → JetStream → consumer.
- Edge publishes with JetStream publish acks: the gRPC call returns success only
  after the stream has stored the message.

## Consequences

- Delivery is at-least-once. Consumers must tolerate redelivery; the demo
  workload is idempotent by construction (processing = metrics + simulated
  work, no external side effects).
- Single NATS server = no bus HA. Killing the NATS pod is a different demo
  (publish errors at the edge, recovery on restart) and must be described as
  such.
- NATS exposes monitoring on `:8222`; the official exporter or VictoriaMetrics
  scrape config covers stream/consumer metrics.

## Rejected alternatives

- **Core NATS**: drops messages without subscribers.
- **Kafka / Redpanda**: right tool at real scale; far beyond the RAM budget
  here.
- **RabbitMQ**: workable, heavier, and the C6 story being mirrored is NATS.
