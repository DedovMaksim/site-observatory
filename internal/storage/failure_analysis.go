package storage

import (
 "context"
 "database/sql"
 "fmt"
 "strings"
 "time"
)

type TransientFailure struct {
 MonitorID int64
 Name,RecoveredAt string
 Failures int
}
type MassFailure struct {
 ID int64
 StartedAt,EndedAt string
 Domains int
}
func(d *DB) MigrateFailureAnalysis()error{
 _,e:=d.Exec(`CREATE TABLE IF NOT EXISTS transient_failures (
 id INTEGER PRIMARY KEY,
 monitor_id INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
 recovered_at TEXT NOT NULL, failures INTEGER NOT NULL CHECK(failures IN (1,2))
 );
 CREATE INDEX IF NOT EXISTS idx_transient_recovered ON transient_failures(recovered_at);
 CREATE TABLE IF NOT EXISTS mass_failures (
 id INTEGER PRIMARY KEY,started_at TEXT NOT NULL,ended_at TEXT NOT NULL DEFAULT '',domains INTEGER NOT NULL
 );
 CREATE UNIQUE INDEX IF NOT EXISTS idx_mass_active ON mass_failures((1)) WHERE ended_at='';
 `)
 return e
}
func recordTransient(ctx context.Context,tx *sql.Tx,id int64,n int,at string)error{
 _,e:=tx.ExecContext(ctx,`INSERT INTO transient_failures(monitor_id,recovered_at,failures) VALUES(?,?,?)`,id,at,n)
 return e
}
func(d *DB) TransientFailures(limit int)([]TransientFailure,error){
 rows,e:=d.Query(`SELECT t.monitor_id,m.name,t.recovered_at,t.failures FROM transient_failures t JOIN monitors m ON m.id=t.monitor_id ORDER BY t.recovered_at DESC,t.id DESC LIMIT ?`,limit)
 if e!=nil{return nil,e};defer rows.Close()
 var out []TransientFailure
 for rows.Next(){var v TransientFailure;if e=rows.Scan(&v.MonitorID,&v.Name,&v.RecoveredAt,&v.Failures);e!=nil{return nil,e};out=append(out,v)}
 return out,rows.Err()
}
func(d *DB) MassFailures(limit int)([]MassFailure,error){
 rows,e:=d.Query(`SELECT id,started_at,ended_at,domains FROM mass_failures ORDER BY id DESC LIMIT ?`,limit)
 if e!=nil{return nil,e};defer rows.Close()
 var out []MassFailure
 for rows.Next(){var v MassFailure;if e=rows.Scan(&v.ID,&v.StartedAt,&v.EndedAt,&v.Domains);e!=nil{return nil,e};out=append(out,v)}
 return out,rows.Err()
}

// Correlation is a heuristic, not proof of a server-side network outage.
// Count distinct registered domains with a recent latest network failure;
// HTTP errors, paused monitors and already recovered sites are excluded.
func(d *DB) AnalyzeMassFailures(ctx context.Context,now time.Time)error{
 tx,e:=d.BeginTx(ctx,nil);if e!=nil{return e};defer tx.Rollback()
 stamp:=now.UTC().Format(time.RFC3339)
 since:=now.Add(-5*time.Minute).UTC().Format(time.RFC3339)
 rows,e:=tx.QueryContext(ctx,`SELECT DISTINCT md.domain FROM monitors m JOIN monitor_domains md ON md.monitor_id=m.id
 WHERE m.enabled=1 AND m.failures>0 AND m.last_code=0 AND m.last_checked>=? AND m.last_checked<=?
 AND (LOWER(m.last_error) LIKE '%timeout%' OR LOWER(m.last_error) LIKE '%deadline exceeded%' OR LOWER(m.last_error) LIKE '%lookup %' OR LOWER(m.last_error) LIKE '%network is unreachable%' OR LOWER(m.last_error) LIKE '%connection refused%' OR LOWER(m.last_error) LIKE '%connection reset%' OR LOWER(m.last_error) LIKE '%no route to host%') ORDER BY md.domain`,since,stamp)
 if e!=nil{return e}
 var domains []string
 for rows.Next(){var domain string;if e=rows.Scan(&domain);e!=nil{rows.Close();return e};domains=append(domains,domain)}
 e=rows.Err();rows.Close();if e!=nil{return e}
 n:=len(domains)
 var active int64
 e=tx.QueryRowContext(ctx,`SELECT id FROM mass_failures WHERE ended_at=''`).Scan(&active)
 if e!=nil&&e!=sql.ErrNoRows{return e}
 if n>=3&&active==0{
  if _,e=tx.ExecContext(ctx,`INSERT INTO mass_failures(started_at,domains) VALUES(?,?)`,stamp,n);e!=nil{return e}
  // Split long domain lists without dropping any affected domain.
  lines:=[]string{fmt.Sprintf("⚠️ Возможный массовый сбой\nЗа последние 5 минут сетевые ошибки обнаружены у %d разных доменов.",n),"Домены с сетевыми ошибками:"}
  for _,domain:=range domains{lines=append(lines,"• "+domain)}
  lines=append(lines,"Проверьте сеть сервера мониторинга, DNS и хостинг. Общая причина не подтверждена.","Время: "+notificationTime(stamp))
  // Keep each notification below Telegram's limit and avoid daily-report headers.
  var message strings.Builder
  for _,line:=range lines{
   if message.Len()+len(line)+1>3500&&message.Len()>0{
    if e=EnqueueTelegram(ctx,tx,"DOWN",strings.TrimSpace(message.String()));e!=nil{return e}
    message.Reset();message.WriteString("⚠️ Возможный массовый сбой — продолжение\n")
   }
   message.WriteString(line+"\n")
  }
  if message.Len()>0{if e=EnqueueTelegram(ctx,tx,"DOWN",strings.TrimSpace(message.String()));e!=nil{return e}}
 }else if n<3&&active!=0{
  if _,e=tx.ExecContext(ctx,`UPDATE mass_failures SET ended_at=? WHERE id=?`,stamp,active);e!=nil{return e}
  // Falling below the threshold is not proof of recovery (checks may be stale).
 }
 return tx.Commit()
}
