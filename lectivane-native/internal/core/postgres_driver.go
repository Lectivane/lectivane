package core

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
)

// Keep database/sql transactions, bound parameters, cancellations and prepared
// statements on the underlying pq connection. No value is interpolated in SQL.
type pgConnector struct {
	driver.Connector
	readOnly bool
}
type pgDriverConn interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.QueryerContext
	driver.Pinger
	driver.SessionResetter
	driver.Validator
}
type pgConn struct {
	pgDriverConn
	reads map[string]driver.StmtQueryContext
}

func (c pgConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	p, ok := conn.(pgDriverConn)
	if !ok {
		_ = conn.Close()
		return nil, errors.New("pilote PostgreSQL incompatible")
	}
	cn := pgConn{pgDriverConn: p}
	if c.readOnly {
		cn.reads = make(map[string]driver.StmtQueryContext)
	}
	return cn, nil
}

func (c pgConn) CheckNamedValue(n *driver.NamedValue) error {
	// Flags are integers in both schemas. PostgreSQL also accepts 1/0 in
	// boolean conditions where a placeholder is inferred to be boolean.
	if v, ok := n.Value.(bool); ok {
		n.Value = int64(0)
		if v {
			n.Value = int64(1)
		}
		return nil
	}
	return driver.ErrSkip
}

func (c pgConn) PrepareContext(ctx context.Context, q string) (driver.Stmt, error) {
	return c.pgDriverConn.PrepareContext(ctx, pgSQL(q))
}
func (c pgConn) Prepare(q string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), q)
}

func (c pgConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	rows, err := c.query(ctx, q, args)
	if err != nil {
		return nil, err
	}
	return pgRows{rows}, nil
}

// database/sql serializes use of a physical connection. Reuse prepared reads
// on that session only, with fresh arguments each time. PostgreSQL releases
// the bounded set of plans when the session closes. No results are cached.
func (c pgConn) query(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	if st := c.reads[q]; st != nil {
		return st.QueryContext(ctx, args)
	}
	if c.reads != nil && len(c.reads) < 128 && len(q) <= 8192 &&
		(strings.HasPrefix(q, "SELECT ") || strings.HasPrefix(q, "WITH ")) && !strings.Contains(q, ";") {
		stmt, err := c.PrepareContext(ctx, q)
		if err != nil {
			return nil, err
		}
		if st, ok := stmt.(driver.StmtQueryContext); ok {
			c.reads[q] = st
			return st.QueryContext(ctx, args)
		}
		if err = stmt.Close(); err != nil {
			return nil, err
		}
	}
	return c.pgDriverConn.QueryContext(ctx, pgSQL(q), args)
}

type pgRows struct{ driver.Rows }

func (r pgRows) Next(dest []driver.Value) error {
	if err := r.Rows.Next(dest); err != nil {
		return err
	}
	for i, v := range dest {
		if b, ok := v.(bool); ok {
			dest[i] = int64(0)
			if b {
				dest[i] = int64(1)
			}
		}
	}
	return nil
}

const pgNative = "/* lectivane:postgres */"

func (c pgConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	if strings.HasPrefix(q, pgNative) {
		return c.pgDriverConn.ExecContext(ctx, q[len(pgNative):], args)
	}
	q = pgSQL(q)
	return c.pgDriverConn.ExecContext(ctx, q, args)
}
