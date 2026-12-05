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
    disk. `max_age` is fixed at 24h (below); `max_bytes` is sized in the edge
    chunk.
  - **Discard policy `New`**: when the stream is full, JetStream rejects new
    publishes instead of deleting stored ones. The edge maps that rejection to
    gRPC `RESOURCE_EXHAUSTED`. Backpressure is visible at the edge, and
    `max_bytes` never drops an accepted message. (The default, `Old`, would
    silently delete the oldest unacked messages.)
  - **`max_age` is a loss boundary**: messages older than `max_age` are deleted
    whether acked or not. Set it to 24h. The delivery guarantee below holds
    only while every message is **delivered and acked** within `max_age`,
    counting both the outage and the time to drain the backlog afterwards, not
    just consumer recovery.
  - Dedup: edge sets `Nats-Msg-Id`; JetStream drops a duplicate only if it
    arrives **within the stream's `duplicate_window`** (default 2m). A retry
    after the window is stored again; consumers tolerate that (see below).
- One **durable pull consumer** shared by the consumer replicas, **explicit
  ack**, finite `ack_wait` and `max_ack_pending`. Unacked messages from a
  killed pod are redelivered after `ack_wait`, which is visible on the graphs.
- **Trace context crosses the bus in message headers** (W3C `traceparent`
  injected by the edge, extracted by the consumer via the OTel propagator), so
  one trace spans edge → JetStream → consumer.
- Edge publishes with JetStream publish acks: the gRPC call returns success only
  after the stream has accepted the message.
- **What an ack is worth**: JetStream acks a write before fsyncing it. The
  filestore flushes every `sync_interval` (default 2m), and a single server has
  no replica to recover from. Set **`sync_interval: 1s`**: an acked message
  survives a pod kill or NATS restart, and an OS crash or power loss can lose
  roughly the last second of acked writes. `always` (fsync per write) closes
  the window at a throughput cost the demo doesn't need.

## Consequences

- Delivery is at-least-once **within `max_age`** and **across process
  failures**; a host crash can drop up to `sync_interval` of acked writes.
  Accepted messages are never discarded for space (DiscardNew). Consumers must tolerate redelivery; the demo
  workload is idempotent by construction (processing = metrics + simulated
  work, no external side effects).
- Single NATS server = no bus HA. Killing the NATS pod is a different demo
  (publish errors at the edge, recovery on restart) and must be described as
  such.
- NATS `:8222` serves JSON, not Prometheus metrics, so vmagent can't scrape it
  directly. The official NATS Helm chart's **`promExporter` sidecar**
  (prometheus-nats-exporter, `:7777`) converts it, with the JetStream collector
  on. The chart's exporter container runs with `-prefix=nats` and, when
  JetStream is enabled, `-jsz=all` (chart template
  `files/stateful-set/prom-exporter-container.yaml`). Hence the `nats_*`
  names below; the bare exporter's default prefix is `jetstream_`. vmagent
  scrapes `:7777`. Under
  WorkQueue retention the three signals mean different things, and the
  dashboards label them that way:
  - `nats_stream_total_messages`: **retained queue depth**, everything not yet
    acked, including messages a consumer holds but hasn't acked.
  - `nats_consumer_num_pending`: **undelivered lag**, retained messages no
    consumer has received yet. It reads zero when a dead consumer was holding
    the work.
  - `nats_consumer_num_ack_pending`: **in flight**, delivered but not acked.
    These are redelivered after `ack_wait`.

## Rejected alternatives

- **Core NATS**: drops messages without subscribers.
- **Kafka / Redpanda**: right tool at real scale; far beyond the RAM budget
  here.
- **RabbitMQ**: workable, heavier, and the C6 story being mirrored is NATS.
