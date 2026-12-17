package fixture

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
)

func example(ctx context.Context, db *sql.DB, tx *sql.Tx, err error) error {
	_ = tx.Commit()
	if err == io.EOF {
		return fmt.Errorf("read: %v", err)
	}
	if err != nil {
		return errors.New("unexpected")
	}
	slog.Info("start", "apiKey", "fixture")
	res, err := http.Get("https://example.invalid")
	if err != nil {
		return err
	}
	slog.Info("response", "status", res.StatusCode)
	rows, err := db.QueryContext(context.Background(), "SELECT 1")
	if err != nil {
		return err
	}
	for rows.Next() {
		slog.Info("row")
	}
	return os.Remove("unused")
}
