package mcp

import (
 "context"
 "encoding/json"
 "net/http/httptest"
 "path/filepath"
 "reflect"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/sitemap"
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

func TestCheckedSEOToolsParity(t *testing.T){
 db,e:=storage.Open(filepath.Join(t.TempDir(),"parity.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background()
 id,e:=db.CreateMonitor("Demo","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 a,b:="https://example.com/a","https://example.com/b"
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.RecordSitemap(ctx,id,[]string{a,b},1);e!=nil{t.Fatal(e)}
 if e=db.ConfigureRobots(id,true);e!=nil{t.Fatal(e)}
 if e=db.RecordRobotsForSite(ctx,id,"https://example.com","User-agent: *\nAllow: /");e!=nil{t.Fatal(e)}
 rules:=pageaudit.DiagnoseRobots(pageaudit.ParseSEO("<meta name=robots content=noindex>",nil),true,true,true)
 if e=db.SavePageAudit(ctx,id,storage.PageAuditResult{URL:a,Status:200,Indexability:&storage.PageIndexability{ResponseURL:a,Canonical:pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalSelf,Target:a},Robots:&rules},Redirects:storage.NewPageRedirectSnapshot(sitemap.PageTrace{Status:200,FinalURL:a},nil)});e!=nil{t.Fatal(e)}
 key,e:=db.CreateAPIKey("parity");if e!=nil{t.Fatal(e)}
 srv:=httptest.NewTLSServer(api.New(db));defer srv.Close()
 remote,e:=NewRemoteService(srv.URL,key);if e!=nil{t.Fatal(e)}
 remote.client.Transport=srv.Client().Transport
 local:=observatory.New(db)
 normalize:=func(v any)map[string]any{t.Helper();raw,e:=json.Marshal(v);if e!=nil{t.Fatal(e)};var out map[string]any;if e=json.Unmarshal(raw,&out);e!=nil{t.Fatal(e)};delete(out,"evaluated_at");return out}
 for _,raw:=range []string{
  `{"name":"get_indexability_summary","arguments":{"monitor_id":1}}`,
  `{"name":"get_seo_page_diagnostics","arguments":{"monitor_id":1,"url":"https://example.com/a"}}`,
  `{"name":"get_seo_page_diagnostics","arguments":{"monitor_id":1,"url":"https://example.com/b"}}`,
  `{"name":"get_seo_conflicts","arguments":{"monitor_id":1,"limit":1}}`,
 }{
  a,e:=call(local,json.RawMessage(raw));if e!=nil{t.Fatal(e)}
  b,e:=call(remote,json.RawMessage(raw));if e!=nil{t.Fatal(e)}
  if !reflect.DeepEqual(normalize(a),normalize(b)){t.Fatalf("local and remote mismatch for %s",raw)}
 }
}
