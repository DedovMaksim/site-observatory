package pageauditwatch

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "path/filepath"
 "strings"
 "testing"

 "example.com/site-observatory/internal/api"
 "example.com/site-observatory/internal/mcp"
 "example.com/site-observatory/internal/observatory"
 "example.com/site-observatory/internal/storage"
 "example.com/site-observatory/internal/sitemap"
)

func TestManualRecrawlEndToEnd(t *testing.T){
 db,e:=storage.Open(filepath.Join(t.TempDir(),"e2e.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background()
 id,e:=db.CreateMonitor("Example","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 u:="https://example.com/a"
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.RecordSitemap(ctx,id,[]string{u},1);e!=nil{t.Fatal(e)}
 if e=db.ConfigurePageAudit(id,true);e!=nil{t.Fatal(e)}
 if e=db.SavePageAudit(ctx,id,storage.PageAuditResult{URL:u,Status:200,Title:"Old",Canonical:u});e!=nil{t.Fatal(e)}
 if _,e=db.QueuePageAudit(ctx,id,u);e!=nil{t.Fatal(e)}
 r:=New(db);calls:=0
 r.fetchTrace=func(_ context.Context,site,page string)(sitemap.PageTrace,error){
  calls++
  if site!="https://example.com"||page!=u{t.Fatalf("wrong target %s %s",site,page)}
  return sitemap.PageTrace{Status:200,Body:`<html><head><title>New</title><link rel="canonical" href="https://example.com/a"><meta name="description" content="Описание"><meta name="robots" content="index, follow"></head><body><h1>Заголовок</h1><h3>Раздел</h3></body></html>`,Header:http.Header{"Content-Type":[]string{"text/html; charset=utf-8"}},FinalURL:u},nil
 }
 r.tick(ctx);r.tick(ctx)
 if calls!=1{t.Fatalf("expected one fetch, got %d",calls)}
 p,e:=db.PageAuditManualProgress(id);if e!=nil||p.Completed!=1||p.Pending!=0||p.FinishedAt==""{t.Fatalf("progress %+v %v",p,e)}
 rows,e:=db.PageAuditFiltered(storage.PageAuditFilter{MonitorID:id,Status:"heading-skips"});if e!=nil||len(rows.Results)!=1{t.Fatalf("filter %+v %v",rows,e)}
 v:=rows.Results[0];if v.Title!="New"||v.Description!="Описание"||v.DescriptionLength!=8||v.H1!="Заголовок"||v.HeadingCounts!=[6]int{1,0,1}||v.HeadingLevelSkips!=1{t.Fatalf("snapshot %+v",v)}
 idx,e:=db.PageIndexabilityForURL(id,u);if e!=nil||idx==nil||idx.Canonical.Status!="self"||idx.Canonical.Target!=u||idx.Robots==nil||idx.Robots.Googlebot.IndexStatus!="allowed"{t.Fatalf("indexability %+v %v",idx,e)}
 redirects,e:=db.PageRedirectsForURL(id,u);if e!=nil||redirects==nil||!redirects.Complete||redirects.Length.Observed!=0{t.Fatalf("redirects %+v %v",redirects,e)}
 key,e:=db.CreateAPIKey("integration");if e!=nil{t.Fatal(e)}
 req:=httptest.NewRequest("GET","/api/v1/monitors/1/seo-issues?extended_issue=heading-skips",nil);req.Header.Set("Authorization","Bearer "+key)
 w:=httptest.NewRecorder();api.New(db).ServeHTTP(w,req)
 var result observatory.SEOPage
 if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&result)!=nil||len(result.Issues)!=1||result.Issues[0].Extended==nil||result.Issues[0].Extended.Description!=v.Description{t.Fatalf("REST %d %s",w.Code,w.Body.String())}
 var out strings.Builder
 srv:=mcp.Server{Service:observatory.New(db)}
 if e=srv.Serve(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_seo_pages","arguments":{"monitor_id":1,"extended_issue":"heading-skips"}}}`+"\n"),&out);e!=nil{t.Fatal(e)}
 var resp struct{Result struct{IsError bool `json:"isError"`; Structured struct{Data observatory.SEOPage `json:"data"`} `json:"structuredContent"`} `json:"result"`}
 if e=json.Unmarshal([]byte(out.String()),&resp);e!=nil||resp.Result.IsError||len(resp.Result.Structured.Data.Issues)!=1||resp.Result.Structured.Data.Issues[0].Extended==nil||resp.Result.Structured.Data.Issues[0].Extended.H1!=v.H1{t.Fatalf("MCP %s %v",out.String(),e)}
}

func TestRedirectLoopSnapshotThroughRunner(t *testing.T){
 db,e:=storage.Open(filepath.Join(t.TempDir(),"loop-e2e.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background()
 id,e:=db.CreateMonitor("Example","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 u:="https://example.com/a"
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.RecordSitemap(ctx,id,[]string{u},1);e!=nil{t.Fatal(e)}
 if e=db.ConfigurePageAudit(id,true);e!=nil{t.Fatal(e)}
 r:=New(db)
 r.fetchTrace=func(context.Context,string,string)(sitemap.PageTrace,error){
  return sitemap.PageTrace{Loop:true,LoopURL:u,LastResponseURL:u,LastResponseStatus:301,Hops:[]sitemap.RedirectHop{{From:u,To:u,Status:301}}},sitemap.ErrRedirectLoop
 }
 r.tick(ctx)
 got,e:=db.PageRedirectsForURL(id,u);if e!=nil||got==nil||!got.Loop||got.Complete||got.LastResponseStatus!=301||got.Length.Observed!=1{t.Fatalf("loop %+v %v",got,e)}
 if _,e=db.QueuePageAudit(ctx,id,u);e!=nil{t.Fatal(e)}
 r.fetchTrace=func(context.Context,string,string)(sitemap.PageTrace,error){
  return sitemap.PageTrace{Status:200,FinalURL:u,LastResponseURL:u,LastResponseStatus:200,Header:http.Header{"Content-Type":[]string{"text/html"}},Body:"<title>OK</title>"},nil
 }
 r.tick(ctx)
 got,e=db.PageRedirectsForURL(id,u);if e!=nil||got==nil||got.Loop||!got.Complete||got.Length.Observed!=0{t.Fatalf("recovered %+v %v",got,e)}
}
