package mcp

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "net/http"
 "net/http/httptest"
 "path/filepath"
 "strings"
 "testing"

 "example.com/site-observatory/internal/api"
 "example.com/site-observatory/internal/observatory"
 "example.com/site-observatory/internal/storage"
)

func TestLegacyToolsWithCurrentAPI(t *testing.T){
 db,e:=storage.Open(filepath.Join(t.TempDir(),"compat.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 id,e:=db.CreateMonitor("Demo","https://example.com",60,10,true);if e!=nil||id!=1{t.Fatal(id,e)}
 if e=db.SyncMonitorDomain(id,"https://example.com");e!=nil{t.Fatal(e)}
 key,e:=db.CreateAPIKey("compat");if e!=nil{t.Fatal(e)}
 srv:=httptest.NewTLSServer(api.New(db));defer srv.Close()
 remote,e:=NewRemoteService(srv.URL,key);if e!=nil{t.Fatal(e)}
 remote.client.Transport=srv.Client().Transport
 local:=observatory.New(db)
 for _,raw:=range []string{
  `{"name":"get_summary","arguments":{}}`,
  `{"name":"list_monitors","arguments":{}}`,
  `{"name":"get_monitor_status","arguments":{"monitor_id":1}}`,
  `{"name":"list_incidents","arguments":{"monitor_id":1}}`,
  `{"name":"get_seo_issues","arguments":{"monitor_id":1}}`,
  `{"name":"get_seo_pages","arguments":{"monitor_id":1,"extended_issue":"all"}}`,
  `{"name":"get_domain_expiry","arguments":{}}`,
 }{
  a,e:=call(local,json.RawMessage(raw));if e!=nil{t.Fatal(raw,e)}
  b,e:=call(remote,json.RawMessage(raw));if e!=nil{t.Fatal(raw,e)}
  aj,e:=json.Marshal(a);if e!=nil{t.Fatal(e)}
  bj,e:=json.Marshal(b);if e!=nil{t.Fatal(e)}
  if string(aj)!=string(bj){t.Fatalf("different local and remote results for %s: %s vs %s",raw,aj,bj)}
 }
 if e=db.RevokeAPIKey("compat");e!=nil{t.Fatal(e)}
 if _,e=remote.Indexability(context.Background(),id);e==nil||!strings.Contains(e.Error(),"401"){t.Fatal(e)}
}

func TestRemoteSEOErrorsAndVersionMismatch(t *testing.T){
 for _,tc:=range []struct{name string;status int;body string;want error;message string}{
  {"old server",404,"404 page not found",nil,"endpoint not available"},
  {"missing monitor",404,`{"error":"monitor_not_found"}`,sql.ErrNoRows,""},
  {"missing page",404,`{"error":"page_not_found"}`,observatory.ErrSEOPageNotFound,""},
  {"invalid auth",401,"secret test-key",nil,"401"},
  {"redirect",302,"secret test-key",nil,"302"},
  {"null response",200,"null",nil,"invalid API JSON"},
  {"empty object",200,"{}",nil,"invalid SEO page API response"},
  {"wrong URL",200,`{"monitor_id":1,"url":"https://example.com/b"}`,nil,"invalid SEO page API response"},
 }{
  t.Run(tc.name,func(t *testing.T){
   srv:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
    if r.URL.Path!="/api/v1/monitors/1/seo-page"{t.Error("unexpected route",r.URL.Path)}
    w.Header().Set("Location","/unexpected")
    w.WriteHeader(tc.status);fmt.Fprint(w,tc.body)
   }));defer srv.Close()
   remote,e:=NewRemoteService(srv.URL,"test-key");if e!=nil{t.Fatal(e)}
   remote.client.Transport=srv.Client().Transport
   _,e=remote.SEOPageDiagnostics(context.Background(),1,"https://example.com/a")
   if e==nil||strings.Contains(e.Error(),"test-key"){t.Fatal(e)}
   if tc.want!=nil&&!errors.Is(e,tc.want){t.Fatal(e)}
   if tc.message!=""&&!strings.Contains(e.Error(),tc.message){t.Fatal(e)}
  })
 }
}
