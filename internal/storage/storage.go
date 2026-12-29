package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	_ "modernc.org/sqlite"
	"time"
)

type DB struct{ *sql.DB }
type Monitor struct {
	ID                                     int64
	Name, URL, Status, LastError           string
	Interval, Timeout, Failures, Successes int
	Enabled                                bool
	LastCode                               int
	LastLatency                            int64
	LastChecked                            string
	SlowThreshold int
	Slow bool
}
type Check struct {
	ID, MonitorID int64
	CheckedAt     string
	Code          int
	Latency       int64
	Success       bool
	Error         string
	Timing        *CheckTiming `json:"-"`
}
type Incident struct {
	ID, MonitorID              int64
	StartedAt, EndedAt, Reason string
}

func Open(path string) (*DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetConnMaxLifetime(0)
	if _, err = db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000; PRAGMA foreign_keys=ON;`); err != nil {
		db.Close()
		return nil, err
	}
	s := &DB{db}
	if err := s.Migrate(); err != nil { db.Close(); return nil,err }
 if err := s.MigrateHosting(); err != nil { db.Close(); return nil,err }
 if err := s.MigrateObservation(); err != nil { db.Close(); return nil,err }
 if err := s.MigrateFailureAnalysis(); err != nil { db.Close(); return nil,err }
 if err := s.MigrateSlowMonitoring(); err != nil { db.Close(); return nil,err }
 if err := s.MigrateCheckTiming(); err != nil { db.Close(); return nil,err }
 if err := s.MigrateTelegram(); err != nil { db.Close(); return nil,err }
 if err := s.MigrateDiagnostics(); err != nil { db.Close(); return nil,err }
 if err := s.MigrateDomains(); err != nil { db.Close(); return nil,err }
 if err := s.ReconcileDomains(); err != nil { db.Close(); return nil,err }
 if err := s.MigrateSitemap(); err != nil { db.Close(); return nil,err }
 if err := s.MigrateRobots(); err != nil { db.Close(); return nil,err }
 if err := s.MigratePageAudit(); err != nil { db.Close(); return nil,err }
 if err := s.MigratePageLinks(); err != nil { db.Close(); return nil,err }
 if err := s.MigrateLinkChecks(); err != nil { db.Close(); return nil,err }
 if err := s.MigrateAPIKeys(); err != nil { db.Close(); return nil,err }
 return s,nil
}
func (d *DB) Migrate() error {
	_, err := d.Exec(`
CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, username TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS monitors (id INTEGER PRIMARY KEY, name TEXT NOT NULL, url TEXT NOT NULL, interval_sec INTEGER NOT NULL DEFAULT 60, timeout_sec INTEGER NOT NULL DEFAULT 10, enabled INTEGER NOT NULL DEFAULT 1, status TEXT NOT NULL DEFAULT 'UNKNOWN', failures INTEGER NOT NULL DEFAULT 0, successes INTEGER NOT NULL DEFAULT 0, last_code INTEGER NOT NULL DEFAULT 0, last_latency INTEGER NOT NULL DEFAULT 0, last_error TEXT NOT NULL DEFAULT '', last_checked TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS checks (id INTEGER PRIMARY KEY, monitor_id INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE, checked_at TEXT NOT NULL, code INTEGER NOT NULL DEFAULT 0, latency_ms INTEGER NOT NULL DEFAULT 0, success INTEGER NOT NULL, error TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS idx_checks_monitor_time ON checks(monitor_id,checked_at DESC);
CREATE TABLE IF NOT EXISTS incidents (id INTEGER PRIMARY KEY, monitor_id INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE, started_at TEXT NOT NULL, ended_at TEXT NOT NULL DEFAULT '', reason TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS idx_incidents_monitor ON incidents(monitor_id,started_at DESC);
`)
	return err
}
func (d *DB) UserHash() (string, error) {
	var h string
	err := d.QueryRow(`SELECT password_hash FROM users WHERE username='admin'`).Scan(&h)
	return h, err
}
func (d *DB) CreateAdmin(hash string) error {
	_, err := d.Exec(`INSERT INTO users(username,password_hash) VALUES('admin',?)`, hash)
	return err
}
func scanMon(rows *sql.Rows) (Monitor, error) {
	var m Monitor
	var e, slow int
	err := rows.Scan(&m.ID, &m.Name, &m.URL, &m.Interval, &m.Timeout, &e, &m.Status, &m.Failures, &m.Successes, &m.LastCode, &m.LastLatency, &m.LastError, &m.LastChecked, &m.SlowThreshold, &slow)
	m.Slow = slow == 1
	m.Enabled = e == 1
	return m, err
}

const cols = `id,name,url,interval_sec,timeout_sec,enabled,status,failures,successes,last_code,last_latency,last_error,last_checked,COALESCE((SELECT threshold_ms FROM slow_monitoring WHERE monitor_id=monitors.id),2000),COALESCE((SELECT active FROM slow_monitoring WHERE monitor_id=monitors.id),0)`

func (d *DB) Monitors() ([]Monitor, error) {
	rows, err := d.Query(`SELECT ` + cols + ` FROM monitors ORDER BY name,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Monitor{}
	for rows.Next() {
		m, e := scanMon(rows)
		if e != nil {
			return nil, e
		}
		list = append(list, m)
	}
	return list, rows.Err()
}
func (d *DB) Monitor(id int64) (Monitor, error) {
	rows, err := d.Query(`SELECT `+cols+` FROM monitors WHERE id=?`, id)
	if err != nil {
		return Monitor{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		return Monitor{}, sql.ErrNoRows
	}
	return scanMon(rows)
}
func (d *DB) CreateMonitor(name, url string, interval, timeout int, enabled bool, thresholds ...int) (int64, error) {
	threshold, e := slowThreshold(thresholds); if e != nil {return 0,e}
	tx,e:=d.Begin();if e!=nil{return 0,e};defer tx.Rollback()
	r, e := tx.Exec(`INSERT INTO monitors(name,url,interval_sec,timeout_sec,enabled) VALUES(?,?,?,?,?)`, name, url, interval, timeout, enabled)
	if e != nil {return 0,e}
	id,e:=r.LastInsertId();if e!=nil{return 0,e}
	if e=setSlowThreshold(tx,id,threshold);e!=nil{return 0,e}
	return id,tx.Commit()
}
func (d *DB) UpdateMonitor(id int64, name, url string, interval, timeout int, enabled bool, thresholds ...int) error {
	tx,e:=d.Begin();if e!=nil{return e};defer tx.Rollback()
	_,e=tx.Exec(`UPDATE monitors SET name=?,url=?,interval_sec=?,timeout_sec=?,enabled=?,status='UNKNOWN',failures=0,successes=0 WHERE id=?`, name, url, interval, timeout, enabled, id);if e!=nil{return e}
	if _,e=tx.Exec(`INSERT INTO observation_epochs(monitor_id,revision) VALUES(?,2) ON CONFLICT(monitor_id) DO UPDATE SET revision=revision+1`,id);e!=nil{return e}
	if len(thresholds)>0 { threshold,e:=slowThreshold(thresholds);if e!=nil{return e};if e=setSlowThreshold(tx,id,threshold);e!=nil{return e} } else {if _,e=tx.Exec(`UPDATE slow_monitoring SET active=0,slow_count=0,fast_count=0 WHERE monitor_id=?`,id);e!=nil{return e}}
	if _,e=tx.Exec(`DELETE FROM critical_slow_monitoring WHERE monitor_id=?`,id);e!=nil{return e}
 return tx.Commit()
}
func (d *DB) DeleteMonitor(id int64) error {
	_, e := d.Exec(`DELETE FROM monitors WHERE id=?`, id)
	return e
}
func (d *DB) Checks(id int64, limit int) ([]Check, error) {
	rows, e := d.Query(`SELECT c.id,c.monitor_id,c.checked_at,c.code,c.latency_ms,c.success,c.error,t.check_id,t.dns_ms,t.tcp_ms,t.tls_ms,t.ttfb_ms,t.remote_ip,t.redirects FROM checks c LEFT JOIN check_timings t ON t.check_id=c.id WHERE c.monitor_id=? ORDER BY c.checked_at DESC,c.id DESC LIMIT ?`, id, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Check{}
	for rows.Next() {
		var c Check
		var v int
		var timingID, dns, tcp, tls, ttfb, redirects sql.NullInt64
		var ip sql.NullString
		e = rows.Scan(&c.ID, &c.MonitorID, &c.CheckedAt, &c.Code, &c.Latency, &v, &c.Error, &timingID, &dns, &tcp, &tls, &ttfb, &ip, &redirects)
		if timingID.Valid { c.Timing = &CheckTiming{DNSMS: nullableTiming(dns), TCPMS: nullableTiming(tcp), TLSMS: nullableTiming(tls), TTFBMS: nullableTiming(ttfb), RemoteIP: ip.String, Redirects: int(redirects.Int64)} }
		if e != nil {
			return nil, e
		}
		c.Success = v == 1
		out = append(out, c)
	}
	return out, rows.Err()
}
func (d *DB) Incidents(id int64, limit int) ([]Incident, error) {
	rows, e := d.Query(`SELECT id,monitor_id,started_at,ended_at,reason FROM incidents WHERE (?=0 OR monitor_id=?) ORDER BY started_at DESC LIMIT ?`, id, id, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Incident{}
	for rows.Next() {
		var x Incident
		if e = rows.Scan(&x.ID, &x.MonitorID, &x.StartedAt, &x.EndedAt, &x.Reason); e != nil {
			return nil, e
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Record atomically updates the consecutive check counters and incident lifecycle.
func (d *DB) Record(ctx context.Context, id int64, c Check) error {
	tx, e := d.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var status, name, targetURL string
	var failures, successes, enabled int
	e = tx.QueryRowContext(ctx, `SELECT status,failures,successes,name,url,enabled FROM monitors WHERE id=?`, id).Scan(&status, &failures, &successes, &name, &targetURL, &enabled)
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	if enabled==0 {return nil}
	previousFailures:=failures
	ok := 0
	if c.Success {
		ok = 1
		failures = 0
		successes++
	} else {
		failures++
		successes = 0
	}
	next := status
	if !c.Success && failures >= 3 {
		next = "DOWN"
	}
	if c.Success && successes >= 2 {
		next = "UP"
	}
	res, e := tx.ExecContext(ctx, `INSERT INTO checks(monitor_id,checked_at,code,latency_ms,success,error) VALUES(?,?,?,?,?,?)`, id, c.CheckedAt, c.Code, c.Latency, ok, c.Error)
	if e != nil { return e }
	checkID, err := res.LastInsertId(); if err != nil { return err }
	if err=recordObservation(ctx,tx,id,checkID);err!=nil{return err}
	if c.Timing != nil {
		if err = insertCheckTiming(ctx, tx, checkID, c.Timing); err != nil { return err }
	}
	if _, e = tx.ExecContext(ctx, `UPDATE monitors SET status=?,failures=?,successes=?,last_code=?,last_latency=?,last_error=?,last_checked=? WHERE id=?`, next, failures, successes, c.Code, c.Latency, c.Error, c.CheckedAt, id); e != nil {
		return e
	}
	if next == "DOWN" && status != "DOWN" {
        msg := fmt.Sprintf("🔴 Сайт недоступен: %s\n%s\nПричина: %s\nВремя проверки: %s", name, targetURL, notificationReason(c.Error, c.Code), notificationTime(c.CheckedAt))
        if e = EnqueueTelegram(ctx,tx,"DOWN",msg); e != nil { return e }
		_, e = tx.ExecContext(ctx, `INSERT INTO incidents(monitor_id,started_at,reason) VALUES(?,?,?)`, id, c.CheckedAt, c.Error)
		if e != nil {
			return e
		}
	}
	if next == "UP" && status == "DOWN" {
        msg := fmt.Sprintf("🟢 Сайт восстановлен: %s\n%s\nHTTP-статус: %d — сайт доступен\nВремя проверки: %s", name, targetURL, c.Code, notificationTime(c.CheckedAt))
        if e = EnqueueTelegram(ctx,tx,"UP",msg); e != nil { return e }
		_, e = tx.ExecContext(ctx, `UPDATE incidents SET ended_at=? WHERE monitor_id=? AND ended_at=''`, c.CheckedAt, id)
		if e != nil {
			return e
		}
	}
	if c.Success && previousFailures>0 && previousFailures<3 && status=="UP" {
		if e=recordTransient(ctx,tx,id,previousFailures,c.CheckedAt);e!=nil{return e}
	}
	if e=recordSlow(ctx,tx,id,name,targetURL,next,c,checkID);e!=nil{return e}
	return tx.Commit()
}
func (d *DB) Prune(ctx context.Context) error {
	cutoff := time.Now().UTC().Add(-30 * 24 * time.Hour).Format(time.RFC3339)
	r, e := d.ExecContext(ctx, `DELETE FROM checks WHERE checked_at < ?`, cutoff)
	if e != nil {
		return e
	}
	if _,e=d.ExecContext(ctx, `DELETE FROM transient_failures WHERE recovered_at < ?`,cutoff);e!=nil{return e}
	if _,e=d.ExecContext(ctx, `DELETE FROM mass_failures WHERE ended_at<>'' AND ended_at < ?`,cutoff);e!=nil{return e}
	_, e = d.ExecContext(ctx, `PRAGMA wal_checkpoint(PASSIVE)`)
	if e != nil {
		return fmt.Errorf("prune deleted %v rows but checkpoint failed: %w", r, e)
	}
	return nil
}
