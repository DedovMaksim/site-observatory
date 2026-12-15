package storage

import (
 "context"
 "database/sql"
 "time"

 "example.com/site-observatory/internal/pageaudit"
)

const maxCanonicalHops = 32

// CanonicalTargetCheck describes the immediate target using stored observations.
// A checked target may still have unknown canonical diagnostics (legacy row).
type CanonicalTargetCheck struct {
 URL string
 InSitemap bool
 Checked bool
 Ambiguous bool
 HTTPStatus int
 HTTPProblem bool
 Noindex bool
 RedirectKnown bool
 Redirect bool
 CheckedAt string
 CrawlAccess RobotsAccess
}

// CanonicalGraphResult describes observed links, not live target availability.
// Chain includes the source and each traversed target; a repeated URL closes a cycle.
type CanonicalGraphResult struct {
 Target CanonicalTargetCheck
 Chain []string
 HasChain bool
 Cycle bool
 Incomplete bool
 LimitReached bool
}

type canonicalGraphNode struct {
 raw, checkedAt, response, target, status, lastError string
 httpStatus int
 noindex bool
 checked bool
}

// CanonicalGraph loads the current sitemap and one stored robots snapshot.
// Recomputing on read avoids stale derived relations when a target is revisited.
// It never follows canonical URLs over the network.
func(d *DB) CanonicalGraph(ctx context.Context,id int64)(map[string]CanonicalGraphResult,error){
 rows,err:=d.QueryContext(ctx,`SELECT s.url,p.checked_at,p.http_status,p.noindex,p.last_error,
 COALESCE(i.response_url,''),COALESCE(i.canonical_status,''),COALESCE(i.canonical_target,'')
 FROM sitemap_urls s
 LEFT JOIN page_audit_results p ON p.monitor_id=s.monitor_id AND p.url=s.url
 LEFT JOIN page_audit_indexability i ON i.monitor_id=p.monitor_id AND i.url=p.url AND i.checked_at=p.checked_at
 WHERE s.monitor_id=?`,id)
 if err!=nil{return nil,err}
 defer rows.Close()
 nodes:=map[string]canonicalGraphNode{}
 ambiguous:=map[string]bool{}
 for rows.Next(){
  var n canonicalGraphNode
  var checkedAt,lastError sql.NullString
  var httpStatus,noindex sql.NullInt64
  if err=rows.Scan(&n.raw,&checkedAt,&httpStatus,&noindex,&lastError,&n.response,&n.status,&n.target);err!=nil{return nil,err}
  n.checked=checkedAt.Valid
  n.checkedAt=checkedAt.String
  n.httpStatus=int(httpStatus.Int64)
  n.noindex=noindex.Int64!=0
  n.lastError=lastError.String
  key,e:=pageaudit.NormalizePageURL(n.raw)
  if e!=nil{continue}
  if _,ok:=nodes[key.URL];ok{ambiguous[key.URL]=true}
  nodes[key.URL]=n
 }
 if err=rows.Err();err!=nil{return nil,err}
 if err=rows.Close();err!=nil{return nil,err}
 graph:=analyzeCanonicalGraph(nodes,ambiguous)
 if len(graph)==0{return graph,nil}
 evaluator,err:=d.LoadRobotsAccess(ctx,id,time.Now())
 if err!=nil{return nil,err}
 // A target may be outside the sitemap but still covered by this origin.
 // Reuse each unique target decision without fetching the URL.
 cache:=map[string]RobotsAccess{}
 for source,result:=range graph{
  access,ok:=cache[result.Target.URL]
  if !ok{access=evaluator.Evaluate(result.Target.URL);cache[result.Target.URL]=access}
  result.Target.CrawlAccess=access
  graph[source]=result
 }
 return graph,nil
}

func analyzeCanonicalGraph(nodes map[string]canonicalGraphNode,ambiguous map[string]bool)map[string]CanonicalGraphResult{
 out:=map[string]CanonicalGraphResult{}
 for source,n:=range nodes{
  if ambiguous[source]||!n.checked||n.httpStatus<200||n.httpStatus>=300||n.lastError!=""||n.status!=string(pageaudit.CanonicalOther)||n.target==""{continue}
  g:=CanonicalGraphResult{Chain:[]string{source},Target:CanonicalTargetCheck{URL:n.target}}
  target,ok:=nodes[n.target]
  g.Target.InSitemap=ok
  g.Target.Ambiguous=ambiguous[n.target]
  if ok&&!g.Target.Ambiguous {
   g.Target.Checked=target.checked
   g.Target.CheckedAt=target.checkedAt
   if target.checked{
    g.Target.HTTPStatus=target.httpStatus
    g.Target.HTTPProblem=target.httpStatus==0||target.httpStatus>=400||target.lastError!=""
    // Noindex from a failed response is not a confirmed directive.
    g.Target.Noindex=!g.Target.HTTPProblem&&target.httpStatus>=200&&target.httpStatus<300&&target.noindex
    if target.response!=""{
     final,e:=pageaudit.NormalizePageURL(target.response)
     if e==nil{g.Target.RedirectKnown=true;g.Target.Redirect=final.URL!=n.target}
    }
    if target.httpStatus>=300&&target.httpStatus<400{g.Target.RedirectKnown=true;g.Target.Redirect=true}
   }
  }
  seen:=map[string]bool{source:true}
  next:=n.target
  for hop:=0;hop<maxCanonicalHops;hop++{
   g.Chain=append(g.Chain,next)
   if seen[next]{g.Cycle=true;break}
   seen[next]=true
   v,exists:=nodes[next]
   if !exists||ambiguous[next]||!v.checked {g.Incomplete=true;break}
   if v.httpStatus<200||v.httpStatus>=300||v.lastError!=""{g.Incomplete=true;break}
   // A canonical observed after a redirect belongs to the final response,
   // not the original sitemap URL. Do not invent a canonical edge for it.
   final,e:=pageaudit.NormalizePageURL(v.response)
   if e!=nil||final.URL!=next{g.Incomplete=true;break}
   if v.status==string(pageaudit.CanonicalSelf)||v.status==string(pageaudit.CanonicalMissing){break}
   if v.status!=string(pageaudit.CanonicalOther)||v.target==""{g.Incomplete=true;break}
   g.HasChain=true
   next=v.target
   if hop==maxCanonicalHops-1{g.LimitReached=true;g.Incomplete=true}
  }
  // The source declaration likewise must belong to its own URL.
  final,e:=pageaudit.NormalizePageURL(n.response)
  if e!=nil||final.URL!=source{g.Chain=nil;g.HasChain=false;g.Cycle=false;g.LimitReached=false;g.Incomplete=true}
  out[n.raw]=g
 }
 return out
}
