package api

import (
 "context"
 "encoding/json"
 "fmt"
 "net/http/httptest"
 "net/url"
 "path/filepath"
 "testing"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/sitemap"
 "example.com/site-observatory/internal/storage"
)

func TestSEOPageDiagnosticsAPI(t *testing.T){
 db,e:=storage.Open(filepath.Join(t.TempDir(),"page.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background()
 id,e:=db.CreateMonitor("Demo","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 a,b,c:="https://example.com/a?q=1&x=2","https://example.com/b","https://example.com/c"
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.RecordSitemap(ctx,id,[]string{a,b,c},1);e!=nil{t.Fatal(e)}
 if e=db.ConfigureRobots(id,true);e!=nil{t.Fatal(e)}
 if e=db.RecordRobotsForSite(ctx,id,"https://example.com","User-agent: *\nAllow: /");e!=nil{t.Fatal(e)}
 normal:=pageaudit.RobotsScopeDiagnosis{IndexStatus:"unspecified"}
 blocked:=pageaudit.RobotsScopeDiagnosis{IndexStatus:"blocked",Combined:pageaudit.RobotsRules{Noindex:true}}
 if e=db.SavePageAudit(ctx,id,storage.PageAuditResult{URL:a,Status:200,Redirects:storage.NewPageRedirectSnapshot(sitemap.PageTrace{Status:200,FinalURL:a},nil),Indexability:&storage.PageIndexability{ResponseURL:a,Canonical:pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalSelf,Target:a},Robots:&pageaudit.RobotsDiagnosis{All:normal,Googlebot:normal,Yandex:blocked}}});e!=nil{t.Fatal(e)}
 if e=db.SavePageAudit(ctx,id,storage.PageAuditResult{URL:b,Error:"loop",Redirects:storage.NewPageRedirectSnapshot(sitemap.PageTrace{Loop:true,LoopURL:b,Hops:[]sitemap.RedirectHop{{From:b,To:b,Status:301}}},sitemap.ErrRedirectLoop)});e!=nil{t.Fatal(e)}
 token,e:=db.CreateAPIKey("page-test");if e!=nil{t.Fatal(e)}
 h:=New(db);base:=fmt.Sprintf("/api/v1/monitors/%d/seo-page",id)
 request:=func(path,auth string,want int)map[string]any{
  t.Helper();r:=httptest.NewRequest("GET",path,nil);if auth!=""{r.Header.Set("Authorization",auth)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())}
  var v map[string]any;if e:=json.Unmarshal(w.Body.Bytes(),&v);e!=nil{t.Fatal(e)};return v
 }
 auth:="Bearer "+token
 query:=func(raw string)string{return base+"?url="+url.QueryEscape(raw)}
 request(query(a),"",401)
 request(base,auth,400)
 request(query("file:///etc/passwd"),auth,400)
 request(query(a+"#fragment"),auth,400)
 request(query(a)+"&url="+url.QueryEscape(b),auth,400)
 request(query("https://example.com/not-listed"),auth,404)
 request(query("https://other.example/a"),auth,404)
 request("/api/v1/monitors/999999/seo-page?url="+url.QueryEscape(a),auth,404)
 v:=request(query(a),auth,200)
 if v["url"]!=a||v["checked"]!=true||v["response_url"]!=a||v["canonical"]==nil||v["robots"]==nil||v["redirects"]==nil{t.Fatal(v)}
 potential:=v["potential"].(map[string]any)
 if potential["googlebot"].(map[string]any)["status"]!="indexable"||potential["yandex"].(map[string]any)["status"]!="noindex"{t.Fatal(v)}
 findings:=v["conflicts"].([]any)
 if len(findings)!=1||findings[0].(map[string]any)["severity"]!="critical"||findings[0].(map[string]any)["scope"]!="yandex"{t.Fatal(v)}
 v=request(query(b),auth,200)
 if v["fetch_failed"]!=true||v["canonical"]!=nil||v["redirects"]==nil||v["potential"].(map[string]any)["googlebot"].(map[string]any)["status"]!="unavailable"{t.Fatal(v)}
 v=request(query(c),auth,200)
 if v["checked"]!=false||v["canonical"]!=nil||v["robots"]!=nil||v["redirects"]!=nil||v["potential"].(map[string]any)["googlebot"].(map[string]any)["status"]!="unknown"||len(v["conflicts"].([]any))!=0{t.Fatal(v)}
 if e=db.RecordSitemap(ctx,id,[]string{b,c},1);e!=nil{t.Fatal(e)}
 request(query(a),auth,404)
}
