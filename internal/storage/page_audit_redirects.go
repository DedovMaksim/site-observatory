package storage

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"

 "example.com/site-observatory/internal/sitemap"
)

// PageRedirectSnapshot deliberately excludes response bodies and headers.
// Complete means the fetch finished without error, not that HTTP was 2xx.
type PageRedirectSnapshot struct {
 Hops []sitemap.RedirectHop
 FinalURL string
 FinalStatus int
 Length sitemap.RedirectLength
 Codes sitemap.RedirectCodes
 Loop bool
 LoopURL string
 Complete bool
 LastResponseURL string
 LastResponseStatus int
 MalformedLocation bool
}

func NewPageRedirectSnapshot(p sitemap.PageTrace,fetchErr error)*PageRedirectSnapshot{
 // No received response or redirect is not evidence of zero redirects.
 if p.Status==0&&len(p.Hops)==0&&p.LastResponseStatus==0{return nil}
 return &PageRedirectSnapshot{Hops:p.Hops,FinalURL:p.FinalURL,FinalStatus:p.Status,Length:p.RedirectLength(),Codes:p.RedirectCodes(),Loop:p.Loop,LoopURL:p.LoopURL,Complete:fetchErr==nil,LastResponseURL:p.LastResponseURL,LastResponseStatus:p.LastResponseStatus,MalformedLocation:p.MalformedLocation}
}

func savePageRedirects(ctx context.Context,tx *sql.Tx,id int64,v PageAuditResult)error{
 x:=v.Redirects
 if x==nil{
  _,err:=tx.ExecContext(ctx,"DELETE FROM page_audit_redirects WHERE monitor_id=? AND url=?",id,v.URL)
  return err
 }
 data,err:=json.Marshal(x);if err!=nil{return err}
 _,err=tx.ExecContext(ctx,`INSERT INTO page_audit_redirects(monitor_id,url,checked_at,observed,loop,long_chain,limit_reached,diagnostics_json)
 VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(monitor_id,url) DO UPDATE SET checked_at=excluded.checked_at,observed=excluded.observed,loop=excluded.loop,long_chain=excluded.long_chain,limit_reached=excluded.limit_reached,diagnostics_json=excluded.diagnostics_json`,id,v.URL,v.CheckedAt,x.Length.Observed,x.Loop,x.Length.Long,x.Length.LimitReached,string(data))
 return err
}

// PageRedirectsForURL exposes only observations for the latest check and
// current sitemap members, including failed redirect chains.
func(d *DB) PageRedirectsForURL(id int64,raw string)(*PageRedirectSnapshot,error){
 var data string
 err:=d.QueryRow(`SELECT r.diagnostics_json FROM page_audit_redirects r
 JOIN page_audit_results p ON p.monitor_id=r.monitor_id AND p.url=r.url AND p.checked_at=r.checked_at
 JOIN sitemap_urls s ON s.monitor_id=r.monitor_id AND s.url=r.url
 WHERE r.monitor_id=? AND r.url=?`,id,raw).Scan(&data)
 if errors.Is(err,sql.ErrNoRows){return nil,nil}
 if err!=nil{return nil,err}
 var x PageRedirectSnapshot
 if err=json.Unmarshal([]byte(data),&x);err!=nil{return nil,err}
 return &x,nil
}
