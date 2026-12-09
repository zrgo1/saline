package store

import (
	"context"
	"errors"
	"io"
	"net"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// read returns the rows of a query that changes nothing. The database is gone for a
// moment when a new copy takes its place or when it restarts, so if the connection
// is lost, read tries again for about six seconds.
func read[T any](ctx context.Context, s *Store, row pgx.RowToFunc[T], sql string, args ...any) ([]T, error) {
	for wait := 50 * time.Millisecond; ; wait *= 2 {
		rows, err := s.pool.Query(ctx, sql, args...)
		if err == nil {
			var out []T
			if out, err = pgx.CollectRows(rows, row); err == nil {
				return out, nil
			}
		}
		if wait > 4*time.Second || !lost(err) {
			return nil, err
		}
		s.pool.Reset() // The other connections are gone as well.
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(wait):
		}
	}
}

// lost reports whether a query failed because the database could not be reached,
// and not because of the query.
func lost(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "3D000", // The database does not exist.
			"57P01", "57P02", "57P03": // It is stopping or starting, or was dropped.
			return true
		}
		return false
	}
	var connectErr *pgconn.ConnectError
	var netErr net.Error
	return errors.As(err, &connectErr) || errors.As(err, &netErr) || pgconn.SafeToRetry(err) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}
