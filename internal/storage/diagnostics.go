package storage

import (
 "context"
 "database/sql"
 "strconv"
 "strings"
 "time"
)

type Diagnostic struct {
 MonitorID int64
 CheckedAt string
 TLSStatus string
 TLSDays int
 TLSExpiry string
 DNSSummary string
 DNSChanged bool
 Title string
 Canonical string
 Robots string
 SEOStatus string
 Error string
}
type UptimeStats struct {
 Total int
 Successful int
 AvgLatency int64
 Uptime float64
 ObservedSeconds int64 `json:"observed_seconds"`
 AvailableSeconds int64 `json:"available_seconds"`
 WindowSeconds int64 `json:"window_seconds"`
 TimeUptime *float64 `json:"time_uptime"`
 Coverage float64 `json:"coverage"`
}
type GraphPoint struct {
 X int
 Y int
}
func (d *DB) MigrateDiagnostics() error {
 _,e:=d.Exec(`
 CREATE TABLE IF NOT EXISTS diagnostic_results (
  monitor_id INTEGER PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
  checked_at TEXT NOT NULL,
  tls_status TEXT NOT NULL,
  tls_days INTEGER NOT NULL,
  tls_expiry TEXT NOT NULL,
  dns_summary TEXT NOT NULL,
  dns_changed INTEGER NOT NULL DEFAULT 0,
  title TEXT NOT NULL,
  canonical TEXT NOT NULL,
  robots TEXT NOT NULL,
  seo_status TEXT NOT NULL,
  error TEXT NOT NULL
 );
 CREATE TABLE IF NOT EXISTS ssl_diagnostics_disabled (monitor_id INTEGER PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE);
 CREATE TABLE IF NOT EXISTS ssl_diagnostics_revision (monitor_id INTEGER PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE, revision INTEGER NOT NULL);`)
 return e
}
func (d *DB) SaveDiagnostic(ctx context.Context,r Diagnostic)error {return d.saveDiagnostic(ctx,r,-1)}
func (d *DB) SaveDiagnosticRevision(ctx context.Context,r Diagnostic,revision int64)error {return d.saveDiagnostic(ctx,r,revision)}
func (d *DB) saveDiagnostic(ctx context.Context,r Diagnostic,revision int64)error {
 tx,e:=d.BeginTx(ctx,nil);if e!=nil{return e};defer tx.Rollback()
 // Serialize against preference changes before checking the revision.
 if _,e=tx.ExecContext(ctx,"UPDATE monitors SET id=id WHERE id=?",r.MonitorID);e!=nil{return e}
 var disabled bool;var current int64
 if e=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM ssl_diagnostics_disabled WHERE monitor_id=?),COALESCE((SELECT revision FROM ssl_diagnostics_revision WHERE monitor_id=?),0)",r.MonitorID,r.MonitorID).Scan(&disabled,&current);e!=nil{return e}
 if disabled||revision>=0&&revision!=current{
  r.TLSStatus="N/A";if disabled{r.TLSStatus="DISABLED"};r.TLSDays=0;r.TLSExpiry=""
  if strings.HasPrefix(r.Error,"TLS: "){r.Error=""}
 }
 _,e=tx.ExecContext(ctx,`
 INSERT INTO diagnostic_results(monitor_id,checked_at,tls_status,tls_days,tls_expiry,dns_summary,dns_changed,title,canonical,robots,seo_status,error)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
 ON CONFLICT(monitor_id) DO UPDATE SET
 checked_at=excluded.checked_at,tls_status=excluded.tls_status,tls_days=excluded.tls_days,
 tls_expiry=excluded.tls_expiry,dns_changed=CASE WHEN diagnostic_results.dns_summary<>'' AND diagnostic_results.dns_summary<>excluded.dns_summary THEN 1 ELSE 0 END,
 dns_summary=excluded.dns_summary,title=excluded.title,canonical=excluded.canonical,
 robots=excluded.robots,seo_status=excluded.seo_status,error=excluded.error`,
 r.MonitorID,r.CheckedAt,r.TLSStatus,r.TLSDays,r.TLSExpiry,r.DNSSummary,r.DNSChanged,r.Title,r.Canonical,r.Robots,r.SEOStatus,r.Error)
 if e!=nil{return e};return tx.Commit()
}
func (d *DB) Diagnostic(id int64)(Diagnostic,error){
 var r Diagnostic;var changed int
 err:=d.QueryRow(`SELECT d.monitor_id,d.checked_at,CASE WHEN x.monitor_id IS NOT NULL THEN 'DISABLED' ELSE d.tls_status END,CASE WHEN x.monitor_id IS NOT NULL THEN 0 ELSE d.tls_days END,CASE WHEN x.monitor_id IS NOT NULL THEN '' ELSE d.tls_expiry END,d.dns_summary,d.dns_changed,d.title,d.canonical,d.robots,d.seo_status,CASE WHEN x.monitor_id IS NOT NULL AND d.error LIKE 'TLS: %' THEN '' ELSE d.error END FROM diagnostic_results d LEFT JOIN ssl_diagnostics_disabled x ON x.monitor_id=d.monitor_id WHERE d.monitor_id=?`,id).
 Scan(&r.MonitorID,&r.CheckedAt,&r.TLSStatus,&r.TLSDays,&r.TLSExpiry,&r.DNSSummary,&changed,&r.Title,&r.Canonical,&r.Robots,&r.SEOStatus,&r.Error)
 r.DNSChanged=changed==1
 return r,err
}
func (d *DB) Uptime(id int64,since time.Time)(UptimeStats,error){
 return uptimeBetween(context.Background(),d.DB,id,since,time.Now())
}
func (d *DB) LastLatencies(id int64,limit int)([]int64,error){
 rows,e:=d.Query(`SELECT latency_ms FROM (SELECT latency_ms,checked_at,id FROM checks WHERE monitor_id=? ORDER BY checked_at DESC,id DESC LIMIT ?) ORDER BY checked_at ASC,id ASC`,id,limit)
 if e!=nil{return nil,e}
 defer rows.Close()
 var list []int64
 for rows.Next(){var n int64;if e=rows.Scan(&n);e!=nil{return nil,e};list=append(list,n)}
 return list,rows.Err()
}
var _=sql.ErrNoRows

type DiagnosticProblem struct {
 MonitorID int64
 Name string
 Category string
 Detail string
}
func (d *DB) DiagnosticProblems()([]DiagnosticProblem,error){
 rows,err:=d.Query(`
 SELECT m.id,m.name,CASE WHEN x.monitor_id IS NOT NULL THEN 'DISABLED' ELSE d.tls_status END,d.tls_days,d.dns_changed,d.seo_status
 FROM diagnostic_results d JOIN monitors m ON m.id=d.monitor_id LEFT JOIN ssl_diagnostics_disabled x ON x.monitor_id=m.id
 WHERE m.enabled=1 AND ((x.monitor_id IS NULL AND d.tls_status IN ('EXPIRING','ERROR')) OR d.dns_changed=1 OR d.seo_status IN ('WARNING','ERROR')) 
 ORDER BY m.name LIMIT 50`)
 if err!=nil{return nil,err}
 defer rows.Close()
 out:=[]DiagnosticProblem{}
 for rows.Next(){
  var id int64;var name,ssl,seo string;var days,changed int
  if err=rows.Scan(&id,&name,&ssl,&days,&changed,&seo);err!=nil{return nil,err}
  if ssl=="EXPIRING" {out=append(out,DiagnosticProblem{id,name,"SSL","Сертификат истекает через "+itoa(days)+" дн."})}
  if ssl=="ERROR" {out=append(out,DiagnosticProblem{id,name,"SSL","Ошибка TLS-сертификата"})}
  if changed==1 {out=append(out,DiagnosticProblem{id,name,"DNS","Обнаружено изменение IP-адресов"})}
  if seo=="WARNING" {out=append(out,DiagnosticProblem{id,name,"SEO","Отсутствует title или обнаружен noindex"})}
  if seo=="ERROR" {out=append(out,DiagnosticProblem{id,name,"SEO","Не удалось проверить метаданные страницы"})}
 }
 return out,rows.Err()
}
func itoa(n int)string{return strconv.Itoa(n)}

 // Absence of an override means enabled, including all existing monitors.
func(d *DB) SSLDiagnosticsDisabled(id int64)(bool,error){
 disabled,_,e:=d.SSLDiagnosticsPreference(id);return disabled,e
}
func(d *DB) SSLDiagnosticsPreference(id int64)(bool,int64,error){
 var disabled bool;var revision int64
 e:=d.QueryRow("SELECT EXISTS(SELECT 1 FROM ssl_diagnostics_disabled WHERE monitor_id=?),COALESCE((SELECT revision FROM ssl_diagnostics_revision WHERE monitor_id=?),0)",id,id).Scan(&disabled,&revision)
 return disabled,revision,e
}
func(d *DB) SetSSLDiagnosticsDisabled(id int64,disabled bool)error{
 tx,e:=d.Begin();if e!=nil{return e};defer tx.Rollback()
 result,e:=tx.Exec("UPDATE monitors SET id=id WHERE id=?",id);if e!=nil{return e}
 n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 var previous bool
 if e=tx.QueryRow("SELECT EXISTS(SELECT 1 FROM ssl_diagnostics_disabled WHERE monitor_id=?)",id).Scan(&previous);e!=nil{return e}
 if previous==disabled{return tx.Commit()}
 if _,e=tx.Exec("INSERT INTO ssl_diagnostics_revision(monitor_id,revision) VALUES(?,1) ON CONFLICT(monitor_id) DO UPDATE SET revision=revision+1",id);e!=nil{return e}
 if disabled{
  _,e=tx.Exec("INSERT OR IGNORE INTO ssl_diagnostics_disabled(monitor_id) VALUES(?)",id)
 }else{
  _,e=tx.Exec("DELETE FROM ssl_diagnostics_disabled WHERE monitor_id=?",id)
 }
 if e!=nil{return e}
 // Discard the previous certificate result so re-enabling does not revive
 // outdated certificate warnings. DNS/SEO and uptime history are retained.
 if _,e=tx.Exec("UPDATE diagnostic_results SET tls_status='N/A',tls_days=0,tls_expiry='',error=CASE WHEN error LIKE 'TLS: %' THEN '' ELSE error END WHERE monitor_id=?",id);e!=nil{return e}
 return tx.Commit()
}
