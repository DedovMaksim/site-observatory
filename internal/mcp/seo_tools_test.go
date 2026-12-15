package mcp

import (
 "context"
 "encoding/json"
 "net/http/httptest"
 "path/filepath"
 "testing"

 "example.com/site-observatory/internal/api"
 "example.com/site-observatory/internal/observatory"
 "example.com/site-observatory/internal/storage"
)

func TestNewSEOToolsLocalAndRemote(t *testing.T){
 db,e:=storage.Open(filepath.Join(t.TempDir(),"mcp-seo.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 id,e:=db.CreateMonitor("Demo","https://example.com",60,10,true);if e!=nil||id!=1{t.Fatal(id,e)}
 raw:="https://example.com/a?q=1&x=2"
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.RecordSitemap(context.Background(),id,[]string{raw},1);e!=nil{t.Fatal(e)}
 key,e:=db.CreateAPIKey("mcp-seo");if e!=nil{t.Fatal(e)}
 srv:=httptest.NewTLSServer(api.New(db));defer srv.Close()
 remote,e:=NewRemoteService(srv.URL,key);if e!=nil{t.Fatal(e)}
 remote.client.Transport=srv.Client().Transport
 for _,s:=range []Service{observatory.New(db),remote}{
  v,e:=call(s,json.RawMessage(`{"name":"get_indexability_summary","arguments":{"monitor_id":1}}`))
  if e!=nil||v.(observatory.IndexabilitySummary).Total!=1{t.Fatal(v,e)}
  v,e=call(s,json.RawMessage(`{"name":"get_seo_page_diagnostics","arguments":{"monitor_id":1,"url":"https://example.com/a?q=1&x=2"}}`))
  if e!=nil||v.(observatory.SEOPageDiagnostics).URL!=raw||v.(observatory.SEOPageDiagnostics).Checked{t.Fatal(v,e)}
  v,e=call(s,json.RawMessage(`{"name":"get_seo_conflicts","arguments":{"monitor_id":1,"severity":"critical","scope":"googlebot","code":"sitemap_noindex","limit":1,"offset":0}}`))
  if e!=nil||v.(observatory.SEOConflictPage).Total!=0{t.Fatal(v,e)}
  for _,bad:=range []string{
   `{"name":"get_indexability_summary","arguments":{"monitor_id":null}}`,
   `{"name":"get_seo_page_diagnostics","arguments":{"monitor_id":1}}`,
   `{"name":"get_seo_page_diagnostics","arguments":{"monitor_id":1,"url":"https://example.com/not-listed"}}`,
   `{"name":"get_seo_conflicts","arguments":{"monitor_id":1,"scope":"invalid"}}`,
   `{"name":"get_seo_conflicts","arguments":{"monitor_id":1,"offset":null}}`,
   `{"name":"get_seo_conflicts","arguments":{"monitor_id":1,"limit":101}}`,
  }{if _,e=call(s,json.RawMessage(bad));e==nil{t.Fatal("accepted",bad)}}
 }
}
