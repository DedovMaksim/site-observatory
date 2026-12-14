package storage

import (
 "database/sql"
 "errors"
)

type PageAuditManualProgress struct {
 StartedAt,FinishedAt string
 Total,Completed,Skipped,Pending int
 FullSite,Paused bool
}

// Manual progress is separate from historical audit coverage. A completed
// check means a result was persisted, not necessarily a successful HTTP status.
func(d *DB) PageAuditManualProgress(id int64)(PageAuditManualProgress,error){
 var p PageAuditManualProgress
 err:=d.QueryRow(`SELECT p.started_at,p.finished_at,p.total,p.completed,p.skipped,p.full_site,
 (SELECT COUNT(*) FROM page_audit_manual_queue q WHERE q.monitor_id=p.monitor_id),
 NOT (m.enabled=1 AND COALESCE(a.enabled,0)=1 AND COALESCE(s.enabled,0)=1 AND COALESCE(s.has_baseline,0)=1)
 FROM page_audit_manual_progress p JOIN monitors m ON m.id=p.monitor_id
 LEFT JOIN page_audit_settings a ON a.monitor_id=m.id LEFT JOIN sitemap_settings s ON s.monitor_id=m.id
 WHERE p.monitor_id=?`,id).Scan(&p.StartedAt,&p.FinishedAt,&p.Total,&p.Completed,&p.Skipped,&p.FullSite,&p.Pending,&p.Paused)
 if errors.Is(err,sql.ErrNoRows){return PageAuditManualProgress{},nil}
 if p.Pending==0{p.Paused=false}
 return p,err
}
