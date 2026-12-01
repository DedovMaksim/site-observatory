package storage

import (
	"context"
	"database/sql"
	"net"
)

type CheckTiming struct {
	DNSMS, TCPMS, TLSMS, TTFBMS *int64
	RemoteIP string
	Redirects int
}

func (t CheckTiming) IPVersion() string {
	ip:=net.ParseIP(t.RemoteIP)
	if ip==nil {return "—"}
	if ip.To4()!=nil {return "IPv4"}
	return "IPv6"
}

func nullableTiming(n sql.NullInt64) *int64 {
	if !n.Valid {return nil}
	v:=n.Int64
	return &v
}

func (d *DB) MigrateCheckTiming() error {
	_,err:=d.Exec(`CREATE TABLE IF NOT EXISTS check_timings (
		check_id INTEGER PRIMARY KEY REFERENCES checks(id) ON DELETE CASCADE,
		dns_ms INTEGER, tcp_ms INTEGER, tls_ms INTEGER, ttfb_ms INTEGER,
		remote_ip TEXT NOT NULL DEFAULT '', redirects INTEGER NOT NULL DEFAULT 0
	)`)
	return err
}

func insertCheckTiming(ctx context.Context, tx *sql.Tx, id int64, t *CheckTiming) error {
	_,err:=tx.ExecContext(ctx,`INSERT INTO check_timings(check_id,dns_ms,tcp_ms,tls_ms,ttfb_ms,remote_ip,redirects) VALUES(?,?,?,?,?,?,?)`,id,t.DNSMS,t.TCPMS,t.TLSMS,t.TTFBMS,t.RemoteIP,t.Redirects)
	return err
}
