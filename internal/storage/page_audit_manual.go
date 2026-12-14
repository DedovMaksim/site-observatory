package storage

import (
 "context"
 "database/sql"
 "errors"
)

var ErrPageAuditUnavailable=errors.New("page audit is disabled or sitemap baseline is unavailable")

// QueuePageAudit schedules existing sitemap URLs only. An empty URL means
// all current sitemap URLs. A repeated request does not duplicate work.
func(d *DB) QueuePageAudit(ctx context.Context,id int64,url string)(int64,error){
 tx,err:=d.BeginTx(ctx,nil);if err!=nil{return 0,err}
 defer tx.Rollback()
 var enabled int
 err=tx.QueryRowContext(ctx,`SELECT m.enabled=1 AND COALESCE(a.enabled,0)=1 AND COALESCE(s.enabled,0)=1 AND COALESCE(s.has_baseline,0)=1
 FROM monitors m LEFT JOIN page_audit_settings a ON a.monitor_id=m.id
 LEFT JOIN sitemap_settings s ON s.monitor_id=m.id WHERE m.id=?`,id).Scan(&enabled)
 if err!=nil{return 0,err}
 if enabled!=1{return 0,ErrPageAuditUnavailable}
 if url!=""{
  var exists int
  if err=tx.QueryRowContext(ctx,"SELECT COUNT(*) FROM sitemap_urls WHERE monitor_id=? AND url=?",id,url).Scan(&exists);err!=nil{return 0,err}
  if exists==0{return 0,sql.ErrNoRows}
 }
 var result sql.Result
 if url==""{
  result,err=tx.ExecContext(ctx,`INSERT INTO page_audit_manual_queue(monitor_id,url,priority)
  SELECT monitor_id,url,1 FROM sitemap_urls WHERE monitor_id=?
  ON CONFLICT(monitor_id,url) DO NOTHING`,id)
 }else{
  result,err=tx.ExecContext(ctx,`INSERT INTO page_audit_manual_queue(monitor_id,url,priority) VALUES(?,?,2)
  ON CONFLICT(monitor_id,url) DO UPDATE SET priority=2 WHERE priority<2`,id,url)
 }
 if err!=nil{return 0,err}
 count,err:=result.RowsAffected();if err!=nil{return 0,err}
 return count,tx.Commit()
}

// Recheck eligibility just before issuing the HTTP request: a queued batch
// can become stale after a monitor is paused or its sitemap changes.
func(d *DB) PageAuditTargetReady(ctx context.Context,item DuePage)(bool,error){
 var count int
 err:=d.QueryRowContext(ctx,`SELECT COUNT(*) FROM sitemap_urls su
 JOIN monitors m ON m.id=su.monitor_id
 JOIN sitemap_settings sm ON sm.monitor_id=m.id
 JOIN page_audit_settings a ON a.monitor_id=m.id
 WHERE m.id=? AND m.url=? AND su.url=? AND m.enabled=1 AND a.enabled=1 AND sm.enabled=1 AND sm.has_baseline=1`,item.MonitorID,item.SiteURL,item.URL).Scan(&count)
 return count==1,err
}
