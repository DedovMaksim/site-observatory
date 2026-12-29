package pageauditwatch

import (
 "context"
 "log"
 "net/http"
 "strings"
 "time"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/sitemap"
 "example.com/site-observatory/internal/storage"
)
type Runner struct {
 DB *storage.DB
 fetchPage func(context.Context,string,string)(int,string,http.Header,string,error)
 fetchTrace func(context.Context,string,string)(sitemap.PageTrace,error)
}
func New(db *storage.DB)*Runner{return &Runner{DB:db,fetchTrace:sitemap.FetchPageTrace}}
func(r *Runner) Run(ctx context.Context){
 r.tick(ctx)
 ticker:=time.NewTicker(time.Minute);defer ticker.Stop()
 for {select{case <-ctx.Done():return;case <-ticker.C:r.tick(ctx)}}
}
func(r *Runner) tick(ctx context.Context){
 pages,err:=r.DB.PageAuditDue(time.Now(),5)
 if err!=nil{log.Printf("page audit queue: %v",err);return}
 for i,item:=range pages{
  if ctx.Err()!=nil{return}
  if i>0{
   t:=time.NewTimer(2*time.Second)
   select{case <-ctx.Done():t.Stop();return;case <-t.C:}
  }
  ready,err:=r.DB.PageAuditTargetReady(ctx,item)
  if err!=nil{log.Printf("page audit target: %v",err);continue}
  if !ready{continue}
  pageCtx,cancel:=context.WithTimeout(ctx,15*time.Second)
  var trace sitemap.PageTrace
  var e error
  var redirects *storage.PageRedirectSnapshot
  if r.fetchPage!=nil{
   // Legacy test seam has no redirect observation.
   trace.Status,trace.Body,trace.Header,trace.FinalURL,e=r.fetchPage(pageCtx,item.SiteURL,item.URL)
  }else{
   fetch:=r.fetchTrace
   if fetch==nil{fetch=sitemap.FetchPageTrace}
   trace,e=fetch(pageCtx,item.SiteURL,item.URL)
   redirects=storage.NewPageRedirectSnapshot(trace,e)
  }
  code,body,headers,finalURL:=trace.Status,trace.Body,trace.Header,trace.FinalURL
  cancel()
  if ctx.Err()!=nil{return}
  result:=storage.PageAuditResult{URL:item.URL,Status:code,Redirects:redirects,LinkSiteURL:item.SiteURL}
  if e!=nil {
   result.Error=e.Error()
   if len(result.Error)>400{result.Error=result.Error[:400]}
  }else{
   result.IsHTML=strings.Contains(strings.ToLower(headers.Get("Content-Type")),"text/html")
   var meta pageaudit.SEO
   if result.IsHTML && code>=200 && code<300 && strings.TrimSpace(body)!="" {
    meta=pageaudit.ParseSEOWithLinks(body,headers,item.SiteURL,finalURL)
    result.Links=meta.Links
   }else{
    meta=pageaudit.ParseSEO(body,headers)
   }
   result.Title=meta.Title
   result.Canonical=meta.Canonical
   result.Robots=meta.Robots
   result.Noindex=pageaudit.Noindex(meta.Robots)
   if code>=200 && code<300 && finalURL!="" {
    diagnosis:=pageaudit.DiagnoseCanonical(finalURL,meta,result.IsHTML && strings.TrimSpace(body)!="")
    robotsDiagnosis:=pageaudit.DiagnoseRobots(meta,result.IsHTML,result.IsHTML && strings.TrimSpace(body)!="",true)
    result.Indexability=&storage.PageIndexability{ResponseURL:finalURL,Canonical:diagnosis,Robots:&robotsDiagnosis}
   }
   if result.IsHTML && code>=200 && code<300 && strings.TrimSpace(body)!="" {
    result.ExtendedKnown=true
    result.Description=meta.Description
    result.DescriptionCount=meta.DescriptionCount
    result.DescriptionLength=meta.DescriptionLength
    result.H1=meta.H1
    result.HeadingCounts=meta.HeadingCounts
    result.EmptyHeadings=meta.EmptyHeadings
    result.HeadingLevelSkips=meta.HeadingLevelSkips
   }
  }
  if err=r.DB.SaveQueuedPageAudit(ctx,item,result);err!=nil{log.Printf("page audit save: %v",err)}
 }
}
