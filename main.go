package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"telemetry-collector/services"
	"time"

	"telemetry-collector/db"
	"telemetry-collector/models"

	"net/http"

	"log/slog"
	"github.com/nats-io/nats.go"
)

var cfg Config

func main() {

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg = loadConfig()
	slog.Info("config loaded", "port", cfg.Port, "db_url", cfg.DBURL, "nats_url", cfg.NATSURL, "service_name", cfg.ServiceName)

	if cfg.DBURL == "" {
		slog.Error("missing DB_URL")
		os.Exit(1)
	}
	if cfg.NATSURL == "" {
		slog.Error("missing NATS_URL")
		os.Exit(1)
	}

	// expose DB_URL to packages that use db.Connect() wrapper
	os.Setenv("DB_URL", cfg.DBURL)

	conn, err := db.Connect()
	if err != nil {
		slog.Error("failed to connect to postgres", "error", err)
		os.Exit(1)
	}
	defer conn.Close(context.Background())

	nc, err := connectNATS(cfg.NATSURL, cfg.ServiceName)
	if err != nil {
		slog.Error("failed to connect to nats", "error", err)
		os.Exit(1)
	}
	defer nc.Close()

	stopCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Subscribe to health events
	_, err = nc.Subscribe("infrastructure.health", func(msg *nats.Msg) {
		slog.Info("received event", "subject", msg.Subject)

		var health models.Health
		if err := json.Unmarshal(msg.Data, &health); err != nil {
			slog.Error("failed to unmarshal health event", "error", err)
			return
		}

		process(nc, health)
	})
	if err != nil {
		panic(err)
	}

	slog.Info("subscribed to infrastructure.health, waiting for events")

	// Register API routes (existing handlers)
	http.HandleFunc("/telemetry", HandleTelemetry)
	http.HandleFunc("/telemetry/", HandleTelemetryByID)
	http.HandleFunc("/telemetry/time", HandleTelemetryByTime)

	// Start API server with graceful shutdown
	server := &http.Server{Addr: ":" + cfg.Port}
	go func() {
		slog.Info("API Server running", "port", cfg.Port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server failed", "error", err)
		}
	}()

	<-stopCtx.Done()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	slog.Info("shutting down")
	server.Shutdown(ctx)
}

// process
func process(nc *nats.Conn, health models.Health) {

	fmt.Println("process() function started")

	fmt.Println("Health Endpoint Data")
	fmt.Println("-----------------------------")
	fmt.Println("Trace Id  :", health.TraceID)
	fmt.Println("Status    :", health.Status)
	fmt.Println("Service   :", health.Service)
	fmt.Println("Version   :", health.Version)
	fmt.Println("Timestamp :", health.Timestamp)
	fmt.Println()

	health.Service = strings.TrimSpace(strings.ToLower(health.Service))
	health.Status = strings.TrimSpace(strings.ToLower(health.Status))

	// STEP 2: Read events.json

	data, err := os.ReadFile("events.json")
	if err != nil {
		panic(err)
	}

	var eventFile models.EventFile

	err = json.Unmarshal(data, &eventFile)
	if err != nil {
		panic(err)
	}

	fmt.Println("Loaded", len(eventFile.Events), "events")

	// STEP 3: Find matching event

	var matchedEvents []models.TelemetryEvent

	for i := range eventFile.Events {

		event := &eventFile.Events[i]

		services.NormalizeTelemetry(&event.Payload)

		if event.Payload.Service == health.Service &&
			event.Payload.ServiceStatus == health.Status {

			matchedEvents = append(matchedEvents, *event)

		}
	}

	if len(matchedEvents) == 0 {
		fmt.Println("No matching event found.")
		return
	}
		conn, err := db.Connect()
	if err != nil {
		panic(err)
	}
	defer conn.Close(context.Background())

	fmt.Println()
	fmt.Println("Connected to PostgreSQL")

	fmt.Println("\nMatched Events")
	fmt.Println("=====================")

	for i, matched := range matchedEvents {
		fmt.Printf("\nEvent %d\n", i+1)
		fmt.Println("Trace ID      :", matched.TraceID)
		fmt.Println("Event ID      :", matched.EventID)
		fmt.Println("Failure Type  :", matched.Payload.FailureType)
		fmt.Println("Service       :", matched.Payload.Service)
		fmt.Println("CPU Usage     :", matched.Payload.CPUUsage)
		fmt.Println("Memory Usage  :", matched.Payload.MemoryUsage)
		fmt.Println("Response Time :", matched.Payload.ResponseTime)
		fmt.Println("Error Count   :", matched.Payload.ErrorCount)
		fmt.Println("Status        :", matched.Payload.ServiceStatus)

		// STEP 4: Convert Timestamp

		var eventTime time.Time

		if health.Timestamp == "" {

			// Endpoint didn't send timestamp
			eventTime = time.Now()

		} else {

			eventTime, err = time.Parse(time.RFC3339, health.Timestamp)
			if err != nil {
				fmt.Println("Invalid endpoint timestamp. Using current time.")
				eventTime = time.Now()
			}
		}

		//  the validation code HERE

		telemetry := models.Telemetry{

			TraceID:       health.TraceID,
			ServiceName:   matched.Payload.Service,
			CPUUsage:      matched.Payload.CPUUsage,
			MemoryUsage:   matched.Payload.MemoryUsage,
			ResponseTime:  float64(matched.Payload.ResponseTime),
			ServiceStatus: matched.Payload.ServiceStatus == "up",
			Timestamp:     eventTime,
		}

		err = services.ValidateTelemetry(telemetry)
		if err != nil {

			err2 := services.InsertInvalidTelemetry(matched, err.Error())
			if err2 != nil {
				panic(err2)
			}

			log := models.Log{
				TraceID:     health.TraceID,
				ServiceName: matched.Payload.Service,
				LogLevel:    "ERROR",
				Message:     err.Error(),
				FailureType: matched.Payload.FailureType,
				EventTime:   eventTime,
			}

			err2 = services.InsertLog(log)
			if err2 != nil {
				panic(err2)
			}

			// Print Invalid Telemetry Table

			continue
		}

		// Insert into Database
		fmt.Println("Insert function started")

		_, err = conn.Exec(
			context.Background(),
			`
		INSERT INTO telemetry
		(   "TraceID",
			"EventID",
			"EventType",
			"Source",
			"CorrelationID",
			"Timestamp",
			"FailureType",
			"Service",
			"CPUUsage",
			"MemoryUsage",
			"ResponseTime",
			"ErrorCount",
			"ServiceStatus"
		)
		VALUES
		($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		`, health.TraceID,
			matched.EventID,
			matched.EventType,
			matched.Source,
			matched.CorrelationID,
			eventTime,
			matched.Payload.FailureType,
			matched.Payload.Service,
			matched.Payload.CPUUsage,
			matched.Payload.MemoryUsage,
			matched.Payload.ResponseTime,
			matched.Payload.ErrorCount,
			matched.Payload.ServiceStatus,
		)

		if err != nil {
			panic(err)
		}

		log := models.Log{
			TraceID:     health.TraceID,
			ServiceName: matched.Payload.Service,
			LogLevel:    "INFO",
			Message:     "Telemetry inserted successfully",
			FailureType: matched.Payload.FailureType,
			EventTime:   eventTime,
		}

		err = services.InsertLog(log)
		if err != nil {
			panic(err)
		}

		err = PublishTelemetry(nc, cfg.TelemetrySubject, matched)
		if err != nil {
			fmt.Println("Failed to publish telemetry:", err)
			continue
		}

		fmt.Println("Telemetry published successfully!")
		fmt.Println("Published Event ID:", matched.EventID)

	}
	fmt.Println()
	fmt.Println("All matched events processed successfully!")
	fmt.Println("\n================ METRICS TABLE ================")

	rows, err := conn.Query(context.Background(), `SELECT  "TraceID",
    "EventID",
    "EventType",
    "Source",
    "CorrelationID",
    "Timestamp",
    "FailureType",
    "Service",
    "CPUUsage",
    "MemoryUsage",
    "ResponseTime",
    "ErrorCount",
    "ServiceStatus" FROM telemetry`)
	if err != nil {
		panic(err)
	}
	defer rows.Close()

	fmt.Printf("%-10s %-15s %-8s %-8s %-8s %-8s %-10s\n",
		"EventID", "Service", "CPU", "Memory", "Resp", "Errors", "Status")

	fmt.Println("--------------------------------------------------------------------------")

	for rows.Next() {

		var traceID, eventID, eventType, source, correlationID string
		var timestamp time.Time
		var failureType, service, status string
		var cpuUsage, memoryUsage, responseTime float64
		var errorCount int

		err = rows.Scan(
			&traceID,

			&eventID,
			&eventType,
			&source,
			&correlationID,
			&timestamp,
			&failureType,
			&service,
			&cpuUsage,
			&memoryUsage,
			&responseTime,
			&errorCount,
			&status,
		)
		if err != nil {
			panic(err)
		}

		fmt.Printf("%-10s %-10s %-15s %-8.2f %-8.2f %-8.2f %-8d %-10s\n",
			traceID,
			eventID,
			service,
			cpuUsage,
			memoryUsage,
			responseTime,
			errorCount,
			status,
		)
	}
	fmt.Println("\n================ INVALID TELEMETRY TABLE ================")

	rows3, err := conn.Query(context.Background(), "SELECT * FROM invalid_telemetry")
	if err != nil {
		panic(err)
	}
	defer rows3.Close()

	fmt.Printf("%-10s %-10s %-15s %-8s %-8s %-8s %-8s %-10s %-40s\n",
		"EventID", "Service", "CPU", "Memory", "Resp", "Errors", "Status", "Validation Error", "time stamp")

	fmt.Println("---------------------------------------------------------------------------------------------------------------")

	for rows3.Next() {
		var traceID, eventID, eventType, source, correlationID string
		var timestamp time.Time
		var failureType, service, status string
		var cpuUsage, memoryUsage, responseTime float64
		var errorCount int
		var validationError string

		err = rows3.Scan(
			&traceID,
			&eventID,
			&eventType,
			&source,
			&correlationID,
			&timestamp,
			&failureType,
			&service,
			&cpuUsage,
			&memoryUsage,
			&responseTime,
			&errorCount,
			&status,
			&validationError,
		)
		if err != nil {
			panic(err)
		}

		fmt.Printf("%-10s %-15s %-8.2f %-8.2f %-8.2f %-8d %-10s %-40s\n",
			eventID,
			service,
			cpuUsage,
			memoryUsage,
			responseTime,
			errorCount,
			status,
			validationError,
		)
	}
	fmt.Println("\n================ LOGS TABLE ================")

	rows2, err := conn.Query(context.Background(), "SELECT * FROM logs")
	if err != nil {
		panic(err)
	}
	defer rows2.Close()

	fmt.Printf("%-4s  %-10s %-18s %-8s %-35s %-18s %-20s\n",
		"ID", "trace ID", "Service", "Level", "Message", "Failure Type", "Event Time")

	fmt.Println("---------------------------------------------------------------------------------------------------------------")

	for rows2.Next() {
		var id int
		var traceID, serviceName, logLevel, message, failureType string
		var eventTime time.Time

		err = rows2.Scan(
			&id,
			&failureType,
			&serviceName,
			&logLevel,
			&message,

			&eventTime,
			&traceID,
		)
		if err != nil {
			panic(err)
		}

		fmt.Printf("%-4d %-10s %-18s %-8s %-35s %-18s %-20s\n",
			id,
			traceID,
			serviceName,
			logLevel,
			message,
			failureType,
			eventTime.Format("2006-01-02 15:04:05"),
		)
	}

}
func HandleTelemetry(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		conn, err := db.Connect()
		if err != nil {
			fmt.Println("Database connection failed:", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer conn.Close(context.Background())

		events, err := services.GetAllTelemetry(conn)
		if err != nil {
			fmt.Println("Fetch telemetry error:", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(events)

		return

	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	// Here, you'll parse the incoming JSON (telemetry data) from the request
	var event models.TelemetryEvent
	err := json.NewDecoder(r.Body).Decode(&event)
	if err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// Now insert the telemetry event into PostgreSQL (use your existing service function)
	conn, err := db.Connect()
	if err != nil {
		fmt.Println("Database Error:", err)
		http.Error(w, "Database connection error", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	err = services.InsertTelemetry(conn, &event)
	if err != nil {
		http.Error(w, "Failed to insert telemetry", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	fmt.Fprintln(w, "Telemetry inserted successfully")
}
func HandleTelemetryByID(w http.ResponseWriter, r *http.Request) {

	id := r.URL.Path[len("/telemetry/"):]

	conn, err := db.Connect()
	if err != nil {
		http.Error(w, "Database Error", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	event, err := services.GetTelemetryByID(conn, id)
	if err != nil {
		http.Error(w, "Telemetry not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(event)
}
func HandleTelemetryByTime(w http.ResponseWriter, r *http.Request) {

	start := r.URL.Query().Get("start")
	end := r.URL.Query().Get("end")
	if start == "" || end == "" {
		http.Error(w, "Both start and end query parameters are required", http.StatusBadRequest)
		return
	}
	conn, err := db.Connect()
	if err != nil {
		http.Error(w, "Database Error", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	events, err := services.GetTelemetryByTime(conn, start, end)
	if err != nil {
		http.Error(w, "Failed to fetch telemetry", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(events)
}
