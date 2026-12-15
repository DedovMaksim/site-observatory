package api

import (
 "context"
 "encoding/json"
 "fmt"
 "net/http/httptest"
 "path/filepath"
 "testing"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/sitemap"
 "example.com/site-observatory/internal/storage"
)

func TestSEOConflictsAPI(t *testing.T){
 db,e:=storage.Open(filepath.Join(t.TempDir(),"conflicts.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background()
 id,e:=db.CreateMonitor("Demo","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 a,b,c:="https://example.com/a","https://example.com/b","https://example.com/c"
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.RecordSitemap(ctx,id,[]string{c,b,a},1);e!=nil{t.Fatal(e)}
 if e=db.ConfigureRobots(id,true);e!=nil{t.Fatal(e)}
 if e=db.RecordRobotsForSite(ctx,id,"https://example.com","User-agent: *\nAllow: /");e!=nil{t.Fatal(e)}
 normal:=pageaudit.RobotsScopeDiagnosis{IndexStatus:"unspecified"}
 blocked:=pageaudit.RobotsScopeDiagnosis{IndexStatus:"blocked",Combined:pageaudit.RobotsRules{Noindex:true}}
 if e=db.SavePageAudit(ctx,id,storage.PageAuditResult{URL:a,Status:200,Redirects:storage.NewPageRedirectSnapshot(sitemap.PageTrace{Status:200,FinalURL:a},nil),Indexability:&storage.PageIndexability{ResponseURL:a,Canonical:pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalSelf,Target:a},Robots:&pageaudit.RobotsDiagnosis{All:normal,Googlebot:blocked,Yandex:blocked}}});e!=nil{t.Fatal(e)}
 if e=db.SavePageAudit(ctx,id,storage.PageAuditResult{URL:b,Status:404,Redirects:storage.NewPageRedirectSnapshot(sitemap.PageTrace{Status:404,FinalURL:b},nil)});e!=nil{t.Fatal(e)}
 token,e:=db.CreateAPIKey("conflict-test");if e!=nil{t.Fatal(e)}
 h:=New(db);base:=fmt.Sprintf("/api/v1/monitors/%d/seo-conflicts",id)
 request:=func(path,auth string,want int)map[string]any{
  t.Helper();r:=httptest.NewRequest("GET",path,nil);if auth!=""{r.Header.Set("Authorization",auth)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())}
  var v map[string]any;if e:=json.Unmarshal(w.Body.Bytes(),&v);e!=nil{t.Fatal(e)};return v
 }
 auth:="Bearer "+token
 request(base,"",401)
 request("/api/v1/monitors/999999/seo-conflicts",auth,404)
 for _,q:=range []string{"severity=bad","scope=bad","code=Bad","limit=1001","offset=-1","scope=page&scope=all"}{request(base+"?"+q,auth,400)}
 v:=request(base,auth,200)
 if v["total"]!=float64(3)||v["sitemap_pages"]!=float64(3)||v["incomplete_pages"]!=float64(2)||v["summary"].(map[string]any)["critical"]!=float64(3){t.Fatal(v)}
 for i,scope:=range []string{"googlebot","yandex","page"}{
  v=request(fmt.Sprintf("%s?limit=1&offset=%d",base,i),auth,200)
  f:=v["conflicts"].([]any)[0].(map[string]any)
  if f["scope"]!=scope||v["total"]!=float64(3){t.Fatal(v)}
  if v["has_more"]!=(i<2){t.Fatal(v)}
 }
 v=request(base+"?severity=critical&scope=yandex&code=sitemap_noindex",auth,200)
 if v["total"]!=float64(1)||v["summary"].(map[string]any)["critical"]!=float64(1){t.Fatal(v)}
 for _,q:=range []string{"severity=info","code=future_rule","offset=99"}{
  v=request(base+"?"+q,auth,200)
  if len(v["conflicts"].([]any))!=0||v["has_more"]!=false||v["next_offset"]!=nil{t.Fatal(v)}
 }
}
