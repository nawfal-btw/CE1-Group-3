package postgres

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DryRun checks the complete-list SQL contract without contacting any database.
func TestListIncidentsQuery(t *testing.T) {
	db, err := gorm.Open(gormpostgres.Open("host=127.0.0.1 port=1 user=unused dbname=unused sslmode=disable"), &gorm.Config{
		DryRun: true, DisableAutomaticPing: true, Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal("dry-run setup failed")
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var query string
	if err := db.Callback().Query().After("gorm:query").Register("test:capture_list", func(tx *gorm.DB) { query = tx.Statement.SQL.String() }); err != nil {
		t.Fatal(err)
	}
	repo := NewIncidentRepo(db, slog.New(slog.NewTextHandler(io.Discard, nil)), otel.Tracer("repository-test"))
	rows, err := repo.ListIncidents(context.Background())
	if err != nil || rows == nil || len(rows) != 0 {
		t.Fatal("empty listing failed")
	}
	if !strings.Contains(query, `FROM "incidents"`) || strings.Contains(query, " LIMIT ") || strings.Contains(query, " WHERE ") ||
		!strings.Contains(query, "ORDER BY created_at_utc ASC NULLS FIRST,id ASC") {
		t.Fatal("listing query is not complete and deterministically ordered")
	}
}
