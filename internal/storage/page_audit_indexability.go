package storage

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"

 "example.com/site-observatory/internal/pageaudit"
)

// PageIndexability is the latest diagnostic snapshot, not an index verdict.
// A nil snapshot means no current successful observation.
type PageIndexability struct {
 ResponseURL string
 Canonical pageaudit.CanonicalDiagnosis
 Robots *pageaudit.RobotsDiagnosis
}

func savePageIndexability(ctx context.Context,tx *sql.Tx,id int64,v PageAuditResult)error{
 if v.Indexability==nil||v.Error!=""||v.Status<200||v.Status>=300 {
  _,err:=tx.ExecContext(ctx,"DELETE FROM page_audit_indexability WHERE monitor_id=? AND url=?",id,v.URL)
  return err
 }
 x:=v.Indexability
 data,err:=json.Marshal(x.Canonical)
 if err!=nil{return err}
 _,err=tx.ExecContext(ctx,`INSERT INTO page_audit_indexability(monitor_id,url,checked_at,response_url,canonical_status,canonical_target,canonical_json)
 VALUES(?,?,?,?,?,?,?) ON CONFLICT(monitor_id,url) DO UPDATE SET checked_at=excluded.checked_at,response_url=excluded.response_url,
 canonical_status=excluded.canonical_status,canonical_target=excluded.canonical_target,canonical_json=excluded.canonical_json`,
 id,v.URL,v.CheckedAt,x.ResponseURL,x.Canonical.Status,x.Canonical.Target,string(data))
 if err!=nil{return err}
 return saveRobotsDiagnosis(ctx,tx,id,v)
}

func saveRobotsDiagnosis(ctx context.Context,tx *sql.Tx,id int64,v PageAuditResult)error{
 x:=v.Indexability.Robots
 if x==nil{
  _,err:=tx.ExecContext(ctx,"DELETE FROM page_audit_robots_diagnostics WHERE monitor_id=? AND url=?",id,v.URL)
  return err
 }
 data,err:=json.Marshal(x);if err!=nil{return err}
 _,err=tx.ExecContext(ctx,`INSERT INTO page_audit_robots_diagnostics(monitor_id,url,checked_at,googlebot_index_status,yandex_index_status,all_index_status,diagnostics_json)
 VALUES(?,?,?,?,?,?,?) ON CONFLICT(monitor_id,url) DO UPDATE SET checked_at=excluded.checked_at,googlebot_index_status=excluded.googlebot_index_status,yandex_index_status=excluded.yandex_index_status,all_index_status=excluded.all_index_status,diagnostics_json=excluded.diagnostics_json`,id,v.URL,v.CheckedAt,x.Googlebot.IndexStatus,x.Yandex.IndexStatus,x.All.IndexStatus,string(data))
 return err
}

// PageIndexabilityForURL only exposes current sitemap members and snapshots
// associated with their latest check.
func(d *DB) PageIndexabilityForURL(id int64,raw string)(*PageIndexability,error){
 var x PageIndexability
 var data string
 var robotsData sql.NullString
 err:=d.QueryRow(`SELECT i.response_url,i.canonical_json,r.diagnostics_json FROM page_audit_indexability i
 JOIN page_audit_results p ON p.monitor_id=i.monitor_id AND p.url=i.url AND p.checked_at=i.checked_at
 JOIN sitemap_urls s ON s.monitor_id=i.monitor_id AND s.url=i.url
 LEFT JOIN page_audit_robots_diagnostics r ON r.monitor_id=i.monitor_id AND r.url=i.url AND r.checked_at=i.checked_at
 WHERE i.monitor_id=? AND i.url=?`,id,raw).Scan(&x.ResponseURL,&data,&robotsData)
 if errors.Is(err,sql.ErrNoRows){return nil,nil}
 if err!=nil{return nil,err}
 if err=json.Unmarshal([]byte(data),&x.Canonical);err!=nil{return nil,err}
 if robotsData.Valid{
  var rules pageaudit.RobotsDiagnosis
  if err=json.Unmarshal([]byte(robotsData.String),&rules);err!=nil{return nil,err}
  x.Robots=&rules
 }
 return &x,nil
}
