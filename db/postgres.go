package db

import (
	"context"
	"os"

	"github.com/jackc/pgx/v5"
)

// Connect reads DB_URL from environment and connects to Postgres.
func Connect() (*pgx.Conn, error) {
	dbURL := os.Getenv("DB_URL")
	return pgx.Connect(context.Background(), dbURL)
}
