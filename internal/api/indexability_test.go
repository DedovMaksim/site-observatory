package api

import (
 "context"
 "encoding/json"
 "fmt"
 "net/http/httptest"
 "path/filepath"
 "testing"
 "time"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/sitemap"
 "example.com/site-observatory/internal/storage"
)

func TestIndexabilityAPI(t *testing.T){
 db,e:=storage.Open(filepath.Join(t.TempDir(),"indexability.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background()
 id,e:=db.CreateMonitor("Demo","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 empty,e:=db.CreateMonitor("Empty","https://example.org",60,10,true);if e!=nil{t.Fatal(e)}
 a,b:="https://example.com/a","https://example.com/b"
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.RecordSitemap(ctx,id,[]string{a,b},1);e!=nil{t.Fatal(e)}
 if e=db.ConfigureRobots(id,true);e!=nil{t.Fatal(e)}
 if e=db.RecordRobotsForSite(ctx,id,"https://example.com","User-agent: *\nAllow: /");e!=nil{t.Fatal(e)}
 normal:=pageaudit.RobotsScopeDiagnosis{IndexStatus:"unspecified"}
 blocked:=pageaudit.RobotsScopeDiagnosis{IndexStatus:"blocked",Combined:pageaudit.RobotsRules{Noindex:true}}
 if e=db.SavePageAudit(ctx,id,storage.PageAuditResult{URL:a,Status:200,Redirects:storage.NewPageRedirectSnapshot(sitemap.PageTrace{Status:200,FinalURL:a},nil),Indexability:&storage.PageIndexability{ResponseURL:a,Canonical:pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalSelf,Target:a},Robots:&pageaudit.RobotsDiagnosis{All:normal,Googlebot:normal,Yandex:blocked}}});e!=nil{t.Fatal(e)}
 token,e:=db.CreateAPIKey("indexability-test");if e!=nil{t.Fatal(e)}
 h:=New(db)
 path:=fmt.Sprintf("/api/v1/monitors/%d/indexability",id)
 request:=func(method,path,auth string,want int)*httptest.ResponseRecorder{
  t.Helper();r:=httptest.NewRequest(method,path,nil);if auth!=""{r.Header.Set("Authorization",auth)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  if w.Code!=want{t.Fatalf("%s %s: %d %s",method,path,w.Code,w.Body.String())}
  if w.Header().Get("Cache-Control")!="no-store"{t.Fatal("cache policy")}
  return w
 }
 request("GET",path,"",401)
 request("GET",path+"?token="+token,"",401)
 request("GET",path,"Bearer invalid",401)
 auth:="Bearer "+token
 request("POST",path,auth,405)
 request("GET","/api/v1/monitors/0/indexability",auth,400)
 request("GET","/api/v1/monitors/999999/indexability",auth,404)
 w:=request("GET",path,auth,200)
 var v map[string]any
 if e=json.Unmarshal(w.Body.Bytes(),&v);e!=nil{t.Fatal(e)}
 if v["monitor_id"]!=float64(id)||v["total"]!=float64(2)||v["checked"]!=float64(1)||v["unchecked"]!=float64(1){t.Fatalf("summary %+v",v)}
 if _,e=time.Parse(time.RFC3339,v["evaluated_at"].(string));e!=nil{t.Fatal(e)}
 for _,scope:=range []string{"all","googlebot","yandex"}{
  counts:=v[scope].(map[string]any)
  total:=float64(0)
  for _,key:=range []string{"indexable","noindex","crawl_blocked","noncanonical","redirect","unavailable","unknown"}{total+=counts[key].(float64)}
  if total!=2||counts["unknown"]!=float64(1)||counts["incomplete"]!=float64(1){t.Fatalf("%s %+v",scope,counts)}
 }
 if v["googlebot"].(map[string]any)["indexable"]!=float64(1)||v["yandex"].(map[string]any)["noindex"]!=float64(1){t.Fatal(v)}
 w=request("GET",fmt.Sprintf("/api/v1/monitors/%d/indexability",empty),auth,200)
 if e=json.Unmarshal(w.Body.Bytes(),&v);e!=nil||v["total"]!=float64(0){t.Fatalf("empty %+v %v",v,e)}
 if e=db.RevokeAPIKey("indexability-test");e!=nil{t.Fatal(e)}
 request("GET",path,auth,401)
}
