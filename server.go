package main

import (
    "context"
    "encoding/json"
    "log/slog"
    "net/http"
    "time"
)

func startServer(port string, stopCtx context.Context) error {
    mux := http.NewServeMux()

    mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
            http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
            return
        }

        w.Header().Set("Content-Type", "application/json")
        w.WriteHeader(http.StatusOK)
        json.NewEncoder(w).Encode(map[string]string{
            "status":  "ok",
            "service": "telemetry",
        })
    })

    server := &http.Server{
        Addr:              ":" + port,
        Handler:           mux,
        ReadHeaderTimeout: 5 * time.Second,
    }

    go func() {
        <-stopCtx.Done()
        ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
        defer cancel()
        slog.Info("shutting down server")
        server.Shutdown(ctx)
    }()

    slog.Info("server starting", "port", port)
    err := server.ListenAndServe()
    if err == http.ErrServerClosed {
        return nil
    }

    return err
}
