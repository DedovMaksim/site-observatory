package storage

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "time"

 "example.com/site-observatory/internal/linkcheck"
)

const (
 LinkBatchLimit = 5
 LinkConfirmationDelay = 10*time.Minute
 LinkNormalInterval = 7*24*time.Hour
 LinkTemporaryInterval = 6*time.Hour
 LinkRateLimitInterval = 24*time.Hour
 LinkPendingMissing = "pending_missing"
 LinkBroken = "broken"
)

func(d *DB) MigrateLinkChecks()error{
 _,err:=d.Exec(`
 CREATE TABLE IF NOT EXISTS link_check_results(
 monitor_id INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
 target_url TEXT NOT NULL,
 checked_ms INTEGER NOT NULL,
 next_ms INTEGER NOT NULL,
 status TEXT NOT NULL,
 http_status INTEGER NOT NULL,
 final_url TEXT NOT NULL,
 method TEXT NOT NULL,
 reason TEXT NOT NULL,
 hops_json TEXT NOT NULL,
 missing_since_ms INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(monitor_id,target_url)
 );
 CREATE INDEX IF NOT EXISTS idx_link_check_due ON link_check_results(monitor_id,next_ms);
 CREATE TRIGGER IF NOT EXISTS link_check_unreferenced AFTER DELETE ON page_link_edges
 WHEN NOT EXISTS(SELECT 1 FROM page_link_edges WHERE monitor_id=OLD.monitor_id AND target_url=OLD.target_url)
 BEGIN
 DELETE FROM link_check_results WHERE monitor_id=OLD.monitor_id AND target_url=OLD.target_url;
 END;
 `)
 return err
}

type DueLink struct{
 MonitorID int64
 SiteURL, URL string
 PreviousCheckedMS int64
 Internal bool
}

type LinkCheckState struct{
 linkcheck.Result
 CheckedMS, NextMS, MissingSinceMS int64
}

// LinkTargetsDue only considers links with at least one successful latest
// source observation. The distinct target is checked once per monitored site.
// External targets must be explicitly opted in by the caller.
func(d *DB) LinkTargetsDue(ctx context.Context,id int64,now time.Time,limit int,includeExternal bool)([]DueLink,error){
 if limit<1||limit>LinkBatchLimit{limit=LinkBatchLimit}
 rows,err:=d.QueryContext(ctx,`SELECT m.id,m.url,e.target_url,COALESCE(r.checked_ms,0),MAX(e.internal)
 FROM page_link_edges e
 JOIN page_link_snapshots s ON s.monitor_id=e.monitor_id AND s.source_url=e.source_url
 JOIN monitors m ON m.id=e.monitor_id
 JOIN page_audit_settings a ON a.monitor_id=m.id
 JOIN sitemap_settings sm ON sm.monitor_id=m.id
 LEFT JOIN link_check_results r ON r.monitor_id=e.monitor_id AND r.target_url=e.target_url
 WHERE m.id=? AND m.enabled=1 AND a.enabled=1 AND sm.enabled=1 AND sm.has_baseline=1
 AND s.fresh=1 AND (e.internal=1 OR ?) AND (r.next_ms IS NULL OR r.next_ms<=?)
 GROUP BY m.id,m.url,e.target_url,r.checked_ms,r.next_ms,r.status
 ORDER BY CASE WHEN r.status='pending_missing' THEN 0 WHEN r.checked_ms IS NULL THEN 1 ELSE 2 END,
 COALESCE(r.next_ms,0),e.target_url LIMIT ?`,id,includeExternal,now.UnixMilli(),limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]DueLink{}
 for rows.Next(){var v DueLink;if err=rows.Scan(&v.MonitorID,&v.SiteURL,&v.URL,&v.PreviousCheckedMS,&v.Internal);err!=nil{return nil,err};out=append(out,v)}
 return out,rows.Err()
}

func linkTargetReady(ctx context.Context,q interface{QueryRowContext(context.Context,string,...any)*sql.Row},item DueLink)(bool,error){
 var ready bool
 err:=q.QueryRowContext(ctx,`SELECT EXISTS(SELECT 1 FROM page_link_edges e
 JOIN page_link_snapshots s ON s.monitor_id=e.monitor_id AND s.source_url=e.source_url
 JOIN monitors m ON m.id=e.monitor_id
 JOIN sitemap_settings sm ON sm.monitor_id=m.id
 JOIN page_audit_settings a ON a.monitor_id=m.id
 LEFT JOIN link_check_results r ON r.monitor_id=e.monitor_id AND r.target_url=e.target_url
 WHERE m.id=? AND m.url=? AND e.target_url=? AND s.fresh=1 AND m.enabled=1 AND sm.enabled=1 AND sm.has_baseline=1 AND a.enabled=1
 AND COALESCE(r.checked_ms,0)=?)`,item.MonitorID,item.SiteURL,item.URL,item.PreviousCheckedMS).Scan(&ready)
 return ready,err
}

func(d *DB) LinkTargetReady(ctx context.Context,item DueLink)(bool,error){
 return linkTargetReady(ctx,d.DB,item)
}

func nextLinkState(previous *LinkCheckState,observation linkcheck.Result,now time.Time)LinkCheckState{
 out:=LinkCheckState{Result:observation,CheckedMS:now.UnixMilli(),NextMS:now.Add(LinkNormalInterval).UnixMilli()}
 switch observation.Status{
 case linkcheck.StatusMissing:
  out.Status=LinkPendingMissing
  out.MissingSinceMS=out.CheckedMS
  if previous!=nil && previous.FinalURL==observation.FinalURL && (previous.Status==LinkPendingMissing||previous.Status==LinkBroken) {
   out.MissingSinceMS=previous.MissingSinceMS
   if previous.Status==LinkBroken||out.CheckedMS-out.MissingSinceMS>=LinkConfirmationDelay.Milliseconds(){out.Status=LinkBroken}
  }
  if out.Status==LinkPendingMissing{out.NextMS=out.MissingSinceMS+LinkConfirmationDelay.Milliseconds()}
 case linkcheck.StatusRateLimited:
  out.NextMS=now.Add(LinkRateLimitInterval).UnixMilli()
 case linkcheck.StatusTemporary,linkcheck.StatusUnreachable,linkcheck.StatusRestricted,linkcheck.StatusHTTPError,linkcheck.StatusRedirectError:
  out.NextMS=now.Add(LinkTemporaryInterval).UnixMilli()
 }
 return out
}

// SaveLinkCheck discards work that was superseded, paused, or lost its last
// fresh source while the network request was in flight.
func(d *DB) SaveLinkCheck(ctx context.Context,item DueLink,observation linkcheck.Result,now time.Time)(bool,error){
 if observation.URL!=item.URL{return false,errors.New("link target mismatch")}
 tx,err:=d.BeginTx(ctx,nil);if err!=nil{return false,err};defer tx.Rollback()
 ready,err:=linkTargetReady(ctx,tx,item)
 if err!=nil||!ready{return false,err}
 var old LinkCheckState
 err=tx.QueryRowContext(ctx,`SELECT status,final_url,checked_ms,missing_since_ms FROM link_check_results WHERE monitor_id=? AND target_url=?`,item.MonitorID,item.URL).Scan(&old.Status,&old.FinalURL,&old.CheckedMS,&old.MissingSinceMS)
 var previous *LinkCheckState
 if err==nil{previous=&old}else if !errors.Is(err,sql.ErrNoRows){return false,err}
 if previous!=nil&&now.UnixMilli()<=previous.CheckedMS{return false,nil}
 state:=nextLinkState(previous,observation,now)
 hops,err:=json.Marshal(state.Hops);if err!=nil{return false,err}
 _,err=tx.ExecContext(ctx,`INSERT INTO link_check_results(monitor_id,target_url,checked_ms,next_ms,status,http_status,final_url,method,reason,hops_json,missing_since_ms)
 VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(monitor_id,target_url) DO UPDATE SET
 checked_ms=excluded.checked_ms,next_ms=excluded.next_ms,status=excluded.status,http_status=excluded.http_status,final_url=excluded.final_url,
 method=excluded.method,reason=excluded.reason,hops_json=excluded.hops_json,missing_since_ms=excluded.missing_since_ms`,
 item.MonitorID,item.URL,state.CheckedMS,state.NextMS,state.Status,state.HTTPStatus,state.FinalURL,state.Method,state.Reason,string(hops),state.MissingSinceMS)
 if err!=nil{return false,err}
 if err=tx.Commit();err!=nil{return false,err}
 return true,nil
}

func(d *DB) LinkCheckForURL(id int64,target string)(*LinkCheckState,error){
 var s LinkCheckState
 var hops string
 s.URL=target
 err:=d.QueryRow(`SELECT checked_ms,next_ms,status,http_status,final_url,method,reason,hops_json,missing_since_ms FROM link_check_results WHERE monitor_id=? AND target_url=?`,id,target).
 Scan(&s.CheckedMS,&s.NextMS,&s.Status,&s.HTTPStatus,&s.FinalURL,&s.Method,&s.Reason,&hops,&s.MissingSinceMS)
 if errors.Is(err,sql.ErrNoRows){return nil,nil}
 if err!=nil{return nil,err}
 if err=json.Unmarshal([]byte(hops),&s.Hops);err!=nil{return nil,err}
 return &s,nil
}
