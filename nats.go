package main

import (
	"encoding/json"
	"log/slog"

	"github.com/nats-io/nats.go"

	"telemetry-collector/models"
)

func connectNATS(natsURL, serviceName string) (*nats.Conn, error) {
	nc, err := nats.Connect(natsURL, nats.Name(serviceName))
	if err != nil {
		return nil, err
	}

	slog.Info("connected to NATS", "url", natsURL)
	return nc, nil
}

func PublishTelemetry(nc *nats.Conn, subject string, event models.TelemetryEvent) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}

	if err := nc.Publish(subject, data); err != nil {
		return err
	}

	return nc.Flush()
}