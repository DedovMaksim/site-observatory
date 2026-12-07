package api

import (
 "context"
 "fmt"
 "encoding/json"
 "time"
 "net/http"
 "net/http/httptest"
 "path/filepath"
 "strings"
 "testing"

 "example.com/site-observatory/internal/storage"
)
func TestBearerOnlyRESTReadAPI(t *testing.T){
 db,err:=storage.Open(filepath.Join(t.TempDir(),"api.db"));if err!=nil{t.Fatal(err)}
 defer db.Close()
 id,err:=db.CreateMonitor("Demo","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 if err=db.SyncMonitorDomain(id,"https://example.com");err!=nil{t.Fatal(err)}
 // Real monitors have many latency samples. An AVG() with decimals must
 // still allow the detailed API request to succeed.
 for _,latency:=range []int64{725,726}{
  if err=db.Record(context.Background(),id,storage.Check{CheckedAt:time.Now().UTC().Format(time.RFC3339),Success:true,Code:200,Latency:latency});err!=nil{t.Fatal(err)}
 }
 token,err:=db.CreateAPIKey("test-client");if err!=nil{t.Fatal(err)}
 server:=httptest.NewServer(New(db));defer server.Close()
 check:=func(path,authorization string,want int)map[string]any{
  t.Helper()
  req,err:=http.NewRequest("GET",server.URL+path,nil);if err!=nil{t.Fatal(err)}
  if authorization!=""{req.Header.Set("Authorization",authorization)}
  resp,err:=server.Client().Do(req);if err!=nil{t.Fatal(err)}
  defer resp.Body.Close()
  if resp.StatusCode!=want{t.Fatalf("%s got %d want %d",path,resp.StatusCode,want)}
  if got:=resp.Header.Get("Cache-Control");got!="no-store"{t.Fatalf("cache policy: %q",got)}
  var content map[string]any
  if err=json.NewDecoder(resp.Body).Decode(&content);err!=nil{t.Fatal(err)}
  return content
 }
 check("/api/v1/summary","",401)
 check("/api/v1/summary","Bearer not-valid",401)
 check("/api/v1/summary?token="+token,"",401)
 data:=check("/api/v1/summary","Bearer "+token,200)
 if data["total"].(float64)!=1{t.Fatalf("summary: %+v",data)}
 check("/api/v1/monitors","Bearer "+token,200)
 check("/api/v1/monitors/1","Bearer "+token,200)
 check("/api/v1/monitors/999999","Bearer "+token,404)
 check("/api/v1/incidents?limit=101","Bearer "+token,400)
 check("/api/v1/incidents","Bearer "+token,200)
 check("/api/v1/domains","Bearer "+token,200)
 check("/api/v1/monitors/1/seo-issues","Bearer "+token,200)
 // API keys never grant write endpoints or cookie-session access.
 req,err:=http.NewRequest("POST",server.URL+"/api/v1/monitors",strings.NewReader("{}"));if err!=nil{t.Fatal(err)}
 req.Header.Set("Authorization","Bearer "+token)
 resp,err:=server.Client().Do(req);if err!=nil{t.Fatal(err)}
 resp.Body.Close()
 if resp.StatusCode!=405{t.Fatalf("write unexpectedly accepted: %d",resp.StatusCode)}
 if err=db.RevokeAPIKey("test-client");err!=nil{t.Fatal(err)}
 check("/api/v1/summary","Bearer "+token,401)
}

func TestSEOIssuePagination(t *testing.T){
 db,e:=storage.Open(filepath.Join(t.TempDir(),"pages.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 id,e:=db.CreateMonitor("Demo","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 tx,e:=db.Begin();if e!=nil{t.Fatal(e)}
 for i:=0;i<1305;i++{
  u:=fmt.Sprintf("https://example.com/%04d",i)
  if _,e=tx.Exec("INSERT INTO sitemap_urls(monitor_id,url) VALUES(?,?)",id,u);e!=nil{tx.Rollback();t.Fatal(e)}
  canonical:=u;status:=200;title:="Title";noindex:=false
  if i<1205{canonical=""};if i<105{title="";noindex=true};if i==1304{status=404;canonical=""}
  if _,e=tx.Exec("INSERT INTO page_audit_results(monitor_id,url,checked_at,http_status,title,canonical,noindex) VALUES(?,?,?,?,?,?,?)",id,u,time.Now().UTC().Format(time.RFC3339),status,title,canonical,noindex);e!=nil{tx.Rollback();t.Fatal(e)}
 }
 if e=tx.Commit();e!=nil{t.Fatal(e)}
 token,e:=db.CreateAPIKey("pagination");if e!=nil{t.Fatal(e)}
 h:=New(db)
 get:=func(q string,status int)map[string]any{
  t.Helper();req:=httptest.NewRequest("GET",fmt.Sprintf("/api/v1/monitors/%d/seo-issues?%s",id,q),nil);req.Header.Set("Authorization","Bearer "+token)
  w:=httptest.NewRecorder();h.ServeHTTP(w,req);if w.Code!=status{t.Fatalf("%s: %d %s",q,w.Code,w.Body.String())}
  var v map[string]any;if e:=json.Unmarshal(w.Body.Bytes(),&v);e!=nil{t.Fatal(e)};return v
 }
 a:=get("canonical=missing&limit=1000",200)
 b:=get("canonical=missing&limit=1000&offset=1000",200)
 if a["total"]!=float64(1205)||a["returned"]!=float64(1000)||a["next_offset"]!=float64(1000)||a["has_more"]!=true||b["returned"]!=float64(205)||b["has_more"]!=false||b["next_offset"]!=nil{t.Fatal("incorrect page metadata")}
 seen:=map[string]bool{}
 for _,page:=range []map[string]any{a,b}{for _,item:=range page["issues"].([]any){v:=item.(map[string]any);u:=v["url"].(string);if seen[u]||v["missing_canonical"]!=true||v["http_status"]!=float64(200){t.Fatalf("invalid result %v",v)};seen[u]=true}}
 if len(seen)!=1205{t.Fatal("missing records")}
 if get("canonical=missing&title=missing&noindex=true",200)["total"]!=float64(105){t.Fatal("combined filters")}
 if get("http_status=404",200)["total"]!=float64(1){t.Fatal("HTTP filter")}
 if get("canonical=missing&offset=2000",200)["returned"]!=float64(0){t.Fatal("offset beyond end")}
 for _,q:=range []string{"limit=1001","offset=-1","canonical=invalid","noindex=maybe","http_status=999","description=missing"}{get(q,400)}
}
