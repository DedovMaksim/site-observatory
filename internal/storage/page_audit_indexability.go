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
 return err
}

// PageIndexabilityForURL only exposes current sitemap members and snapshots
// associated with their latest check.
func(d *DB) PageIndexabilityForURL(id int64,raw string)(*PageIndexability,error){
 var x PageIndexability
 var data string
 err:=d.QueryRow(`SELECT i.response_url,i.canonical_json FROM page_audit_indexability i
 JOIN page_audit_results p ON p.monitor_id=i.monitor_id AND p.url=i.url AND p.checked_at=i.checked_at
 JOIN sitemap_urls s ON s.monitor_id=i.monitor_id AND s.url=i.url
 WHERE i.monitor_id=? AND i.url=?`,id,raw).Scan(&x.ResponseURL,&data)
 if errors.Is(err,sql.ErrNoRows){return nil,nil}
 if err!=nil{return nil,err}
 if err=json.Unmarshal([]byte(data),&x.Canonical);err!=nil{return nil,err}
 return &x,nil
}
