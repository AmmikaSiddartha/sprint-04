-- Create telemetry table
CREATE TABLE IF NOT EXISTS telemetry (
  "TraceID" text,
  "EventID" text PRIMARY KEY,
  "EventType" text,
  "Source" text,
  "CorrelationID" text,
  "Timestamp" timestamptz,
  "FailureType" text,
  "Service" text,
  "CPUUsage" double precision,
  "MemoryUsage" double precision,
  "ResponseTime" double precision,
  "ErrorCount" integer,
  "ServiceStatus" boolean
);

-- Create invalid_telemetry table
CREATE TABLE IF NOT EXISTS invalid_telemetry (
  "TraceID" text,
  "EventID" text PRIMARY KEY,
  "EventType" text,
  "Source" text,
  "CorrelationID" text,
  "Timestamp" timestamptz,
  "FailureType" text,
  "Service" text,
  "CPUUsage" double precision,
  "MemoryUsage" double precision,
  "ResponseTime" double precision,
  "ErrorCount" integer,
  "ServiceStatus" boolean,
  "ValidationError" text
);

-- Create logs table
CREATE TABLE IF NOT EXISTS logs (
  id serial PRIMARY KEY,
  service_name text,
  log_level text,
  message text,
  failure_type text,
  event_time timestamptz,
  "TraceID" text
);
