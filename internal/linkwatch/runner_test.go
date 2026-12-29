package linkwatch

import (
 "context"
 "path/filepath"
 "testing"
 "time"

 "example.com/site-observatory/internal/linkcheck"
 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/storage"
)

func TestRunBatchDeduplicatesAndExcludesExternal(t *testing.T){
 db,err:=storage.Open(filepath.Join(t.TempDir(),"runner.db"));if err!=nil{t.Fatal(err)};defer db.Close()
 ctx:=context.Background()
 site:="https://example.com"
 id,err:=db.CreateMonitor("Example",site,60,10,true);if err!=nil{t.Fatal(err)}
 if err=db.ConfigureSitemap(id,true,site+"/sitemap.xml");err!=nil{t.Fatal(err)}
 urls:=[]string{site+"/a",site+"/b"}
 if err=db.RecordSitemap(ctx,id,urls,1);err!=nil{t.Fatal(err)}
 if err=db.ConfigurePageAudit(id,true);err!=nil{t.Fatal(err)}
 for _,u:=range urls{
  v:=storage.PageAuditResult{URL:u,Status:200,IsHTML:true,LinkSiteURL:site,Links:pageaudit.ParseSEOWithLinks(`<a href="/target">Target</a><a href="https://external.example/">External</a>`,nil,site,u).Links}
  if err=db.SaveQueuedPageAudit(ctx,storage.DuePage{MonitorID:id,SiteURL:site,URL:u},v);err!=nil{t.Fatal(err)}
 }
 calls:=0
 r:=&Runner{db:db,now:time.Now,probe:func(_ context.Context,u string,external bool)linkcheck.Result{
  calls++;if u!=site+"/target"||external{t.Fatal(u,external)}
  return linkcheck.Result{URL:u,FinalURL:u,Status:linkcheck.StatusOK,HTTPStatus:200}
 }}
 n,err:=r.RunBatch(ctx,id,false)
 if err!=nil||n!=1||calls!=1{t.Fatal(n,calls,err)}
 n,err=r.RunBatch(ctx,id,false)
 if err!=nil||n!=0||calls!=1{t.Fatal(n,calls,err)}
}
