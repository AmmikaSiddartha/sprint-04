

package main

import (
    "encoding/json"
    "log"

    "github.com/nats-io/nats.go"
)

func main() {
    nc, err := nats.Connect("nats://localhost:4222")
    if err != nil {
        log.Fatalf("nats connect: %v", err)
    }
    defer nc.Close()

    msg := map[string]string{
        "TraceID":   "test-trace-2",
        "status":    "up",
        "service":   "example",
        "version":   "1.0",
        "timestamp": "2026-07-30T12:00:00Z",
    }

    b, err := json.Marshal(msg)
    if err != nil {
        log.Fatalf("marshal: %v", err)
    }

    if err := nc.Publish("infrastructure.health", b); err != nil {
        log.Fatalf("publish: %v", err)
    }

    if err := nc.Flush(); err != nil {
        log.Fatalf("flush: %v", err)
    }

    log.Println("published health event")
}
