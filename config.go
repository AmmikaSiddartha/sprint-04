package main

import "os"

type Config struct {
    Port            string
    DBURL           string
    NATSURL         string
    ServiceName     string
    TelemetrySubject string
}

func loadConfig() Config {
    return Config{
        Port:             getEnv("PORT", "8080"),
        DBURL:            getEnv("DB_URL", ""),
        NATSURL:          getEnv("NATS_URL", ""),
        ServiceName:      getEnv("SERVICE_NAME", "telemetry"),
        TelemetrySubject: getEnv("TELEMETRY_SUBJECT", "telemetry.events"),
    }
}

func getEnv(key, fallback string) string {
    if val := os.Getenv(key); val != "" {
        return val
    }
    return fallback
}
