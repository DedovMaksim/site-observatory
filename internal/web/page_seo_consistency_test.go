package web

import (
 "context"
 "encoding/json"
 "fmt"
 "net/http/httptest"
 "net/url"
 "path/filepath"
 "testing"
 "time"

 "example.com/site-observatory/internal/api"
 "example.com/site-observatory/internal/observatory"
 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/sitemap"
 "example.com/site-observatory/internal/storage"
)

func TestSEOUIAndAPIConsistency(t *testing.T){
 db,e:=storage.Open(filepath.Join(t.TempDir(),"consistency.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background()
 id,e:=db.CreateMonitor("Demo","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 a,b,c:="https://example.com/a","https://example.com/b","https://example.com/c"
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.RecordSitemap(ctx,id,[]string{a,b,c},1);e!=nil{t.Fatal(e)}
 if e=db.ConfigureRobots(id,true);e!=nil{t.Fatal(e)}
 if e=db.RecordRobotsForSite(ctx,id,"https://example.com","User-agent: *\nAllow: /");e!=nil{t.Fatal(e)}
 rules:=pageaudit.DiagnoseRobots(pageaudit.ParseSEO("<meta name=googlebot content=noindex>",nil),true,true,true)
 if e=db.SavePageAudit(ctx,id,storage.PageAuditResult{URL:a,Status:200,Indexability:&storage.PageIndexability{ResponseURL:a,Canonical:pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalSelf,Target:a},Robots:&rules},Redirects:storage.NewPageRedirectSnapshot(sitemap.PageTrace{Status:200,FinalURL:a},nil)});e!=nil{t.Fatal(e)}
 if e=db.SavePageAudit(ctx,id,storage.PageAuditResult{URL:b,Status:404,Redirects:storage.NewPageRedirectSnapshot(sitemap.PageTrace{Status:404,FinalURL:b},nil)});e!=nil{t.Fatal(e)}
 key,e:=db.CreateAPIKey("consistency");if e!=nil{t.Fatal(e)}
 h:=api.New(db)
 get:=func(path string,dst any){t.Helper();r:=httptest.NewRequest("GET",fmt.Sprintf("/api/v1/monitors/%d/",id)+path,nil);r.Header.Set("Authorization","Bearer "+key);w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=200{t.Fatalf("API %d: %s",w.Code,w.Body.String())};if e:=json.Unmarshal(w.Body.Bytes(),dst);e!=nil{t.Fatal(e)}}
 now:=time.Now()
 rows,e:=db.PageConflictObservations(ctx,id,now);if e!=nil{t.Fatal(e)}
 ui:=makePageIndexabilityView(storage.SummarizePotentialIndexability(rows),now)
 var summary observatory.IndexabilitySummary
 get("indexability",&summary)
 if ui.Total!=summary.Total||ui.Checked!=summary.Checked||ui.Unchecked!=summary.Unchecked{t.Fatal("coverage mismatch")}
 for i,v:=range []observatory.IndexabilityCounts{summary.Googlebot,summary.Yandex}{
  bot:=ui.Bots[i];if bot.Indexable!=v.Indexable||bot.Incomplete!=v.Incomplete{t.Fatal("bot totals mismatch")}
  counts:=[]int{v.Noindex,v.CrawlBlocked,v.Noncanonical,v.Redirect,v.Unavailable,v.Unknown}
  for j,want:=range counts{if bot.Metrics[j].Count!=want{t.Fatal("status count mismatch",bot.Name,j)}}
 }
 for _,raw:=range []string{a,b,c}{
  var page observatory.SEOPageDiagnostics
  get("seo-page?url="+url.QueryEscape(raw),&page)
  detail:=makeConflictDetail(rows[raw])
  if detail.Incomplete!=page.ConflictsIncomplete||len(detail.Findings)!=len(page.Conflicts){t.Fatal("conflict mismatch",raw)}
  for i,d:=range []observatory.IndexabilityDecision{page.Potential.Googlebot,page.Potential.Yandex}{
   label,class:=potentialPresentation(d.Status)
   if detail.Bots[i].Status!=label||detail.Bots[i].Class!=class||detail.Bots[i].Incomplete!=d.Incomplete{t.Fatal("decision mismatch",raw)}
  }
  for _,f:=range page.Conflicts{
   found:=false
   for _,v:=range detail.Findings{severity,class,_:=severityPresentation(f.Severity);if v.Label==conflictLabels[f.Code]&&v.Scope==scopePresentation(f.Scope)&&v.Severity==severity&&v.Class==class&&v.RelatedURL==f.RelatedURL{found=true;break}}
   if !found{t.Fatal("missing UI finding",f)}
  }
 }
}
