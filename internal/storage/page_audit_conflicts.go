package storage

import (
 "context"
 "database/sql"
 "encoding/json"
 "time"

 "example.com/site-observatory/internal/pageaudit"
)

// PageConflictObservation keeps the source evidence available for subsequent
// indexability analysis. No response bodies or network requests are involved.
type PageConflictObservation struct {
 CheckedAt string
 Input pageaudit.ConflictInput
 Analysis pageaudit.ConflictAnalysis
 Potential pageaudit.PotentialIndexability
 Redirects *PageRedirectSnapshot
 CrawlAccess RobotsAccess
}

type conflictObservationRow struct {
 input pageaudit.ConflictInput
 checkedAt string
 redirects *PageRedirectSnapshot
}

// PageConflictObservations recomputes findings for current sitemap members
// using one joined page query and one robots snapshot. Target changes are
// reflected on read, without rewriting the source page's audit.
func(d *DB) PageConflictObservations(ctx context.Context,id int64,now time.Time)(map[string]PageConflictObservation,error){
 tx,err:=d.BeginTx(ctx,nil)
 if err!=nil{return nil,err}
 defer tx.Rollback()
 rows,err:=tx.QueryContext(ctx,`SELECT s.url,p.checked_at,p.http_status,p.last_error,
 i.response_url,i.canonical_json,r.diagnostics_json,x.diagnostics_json
 FROM sitemap_urls s
 LEFT JOIN page_audit_results p ON p.monitor_id=s.monitor_id AND p.url=s.url
 LEFT JOIN page_audit_indexability i ON i.monitor_id=p.monitor_id AND i.url=p.url AND i.checked_at=p.checked_at
 LEFT JOIN page_audit_robots_diagnostics r ON r.monitor_id=i.monitor_id AND r.url=i.url AND r.checked_at=i.checked_at
 LEFT JOIN page_audit_redirects x ON x.monitor_id=p.monitor_id AND x.url=p.url AND x.checked_at=p.checked_at
 WHERE s.monitor_id=?`,id)
 if err!=nil{return nil,err}
 defer rows.Close()
 all:=map[string]conflictObservationRow{}
 normalized:=map[string]string{}
 ambiguous:=map[string]bool{}
 for rows.Next(){
  var row conflictObservationRow
  var checked,lastError,response,canonical,rules,redirects sql.NullString
  var status sql.NullInt64
  in:=&row.input
  if err=rows.Scan(&in.URL,&checked,&status,&lastError,&response,&canonical,&rules,&redirects);err!=nil{return nil,err}
  in.InSitemap=true
  row.checkedAt=checked.String
  in.HTTPStatus=int(status.Int64)
  in.FetchFailed=checked.Valid&&lastError.String!=""
  if checked.Valid&&lastError.String==""&&response.Valid&&response.String!=""{
   in.ResponseURL=response.String
   in.ResponseKnown=true
   if canonical.Valid{
    var c pageaudit.CanonicalDiagnosis
    if err=json.Unmarshal([]byte(canonical.String),&c);err!=nil{return nil,err}
    in.Canonical=&c
   }
   if rules.Valid{
    var r pageaudit.RobotsDiagnosis
    if err=json.Unmarshal([]byte(rules.String),&r);err!=nil{return nil,err}
    in.Robots=&r
   }
  }
  if redirects.Valid{
   var x PageRedirectSnapshot
   if err=json.Unmarshal([]byte(redirects.String),&x);err!=nil{return nil,err}
   row.redirects=&x
   in.RedirectKnown=x.Complete||x.Length.Observed>0||x.Loop||x.Length.LimitReached||x.MalformedLocation||x.Codes.TerminalRedirect
   in.Redirected=x.Length.Observed>0||x.Codes.TerminalRedirect||x.MalformedLocation
   in.RedirectLoop=x.Loop
   in.RedirectLimit=x.Length.LimitReached
   in.RedirectMalformed=x.MalformedLocation
   if x.Complete&&lastError.String==""&&x.FinalStatus==in.HTTPStatus&&x.FinalURL!=""{
    in.ResponseKnown=true
    in.ResponseURL=x.FinalURL
   }
  }
  if in.ResponseKnown{
   // A previous successful audit can establish a changed final URL, but
   // identical final URLs without a trace do not prove zero redirects.
   a,e1:=pageaudit.NormalizePageURL(in.URL)
   b,e2:=pageaudit.NormalizePageURL(in.ResponseURL)
   if e1==nil&&e2==nil&&a.URL!=b.URL{in.RedirectKnown=true;in.Redirected=true}
  }
  all[in.URL]=row
  if u,e:=pageaudit.NormalizePageURL(in.URL);e==nil{
   if _,exists:=normalized[u.URL];exists{ambiguous[u.URL]=true}
   normalized[u.URL]=in.URL
  }
 }
 if err=rows.Err();err!=nil{return nil,err}
 if err=rows.Close();err!=nil{return nil,err}
 out:=make(map[string]PageConflictObservation,len(all))
 if len(all)==0{if err=tx.Commit();err!=nil{return nil,err};return out,nil}
 evaluator,err:=loadRobotsAccess(ctx,tx,id,now)
 if err!=nil{return nil,err}
 // Release the database connection before CPU-only diagnostic evaluation.
 if err=tx.Commit();err!=nil{return nil,err}
 cache:=map[string]RobotsAccess{}
 crawl:=func(raw string)pageaudit.CrawlSignals{
  a,ok:=cache[raw]
  if !ok{a=evaluator.Evaluate(raw);cache[raw]=a}
  return pageaudit.CrawlSignals{
   All:pageaudit.CrawlSignal{Status:a.All.Status,Incomplete:a.All.Incomplete},
   Googlebot:pageaudit.CrawlSignal{Status:a.Googlebot.Status,Incomplete:a.Googlebot.Incomplete},
   Yandex:pageaudit.CrawlSignal{Status:a.Yandex.Status,Incomplete:a.Yandex.Incomplete},
  }
 }
 for raw,row:=range all{
  in:=row.input
  in.Crawl=crawl(raw)
  if in.Canonical!=nil&&in.Canonical.Status==pageaudit.CanonicalOther&&!in.Canonical.Incomplete{
   if u,e:=pageaudit.NormalizePageURL(in.Canonical.Target);e==nil{
    target:=&pageaudit.ConflictTarget{URL:u.URL,Crawl:crawl(u.URL)}
    if key,ok:=normalized[u.URL];ok&&!ambiguous[u.URL]{
     t:=all[key].input
     target.HTTPKnown=t.ResponseKnown
     target.HTTPStatus=t.HTTPStatus
     target.RedirectKnown=t.RedirectKnown
     target.Redirect=t.Redirected
     target.RedirectLoop=t.RedirectLoop
     target.RedirectLimit=t.RedirectLimit
     final,e:=pageaudit.NormalizePageURL(t.ResponseURL)
     if t.ResponseKnown&&e==nil&&final.URL==u.URL&&!t.FetchFailed&&!t.Redirected&&!t.RedirectLoop&&!t.RedirectLimit&&!t.RedirectMalformed&&t.HTTPStatus>=200&&t.HTTPStatus<300&&t.HTTPStatus!=204&&t.HTTPStatus!=205&&t.HTTPStatus!=206{
      target.Robots=t.Robots
     }
    }
    in.Target=target
   }
  }
  out[raw]=PageConflictObservation{CheckedAt:row.checkedAt,Input:in,Analysis:pageaudit.AnalyzeConflicts(in),Potential:pageaudit.AnalyzePotentialIndexability(in),Redirects:row.redirects,CrawlAccess:cache[raw]}
 }
 return out,nil
}
