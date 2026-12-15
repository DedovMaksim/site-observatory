package storage

import (
 "context"
 "errors"
 "path/filepath"
 "reflect"
 "testing"

 "example.com/site-observatory/internal/sitemap"
)

func TestPageRedirectSnapshots(t *testing.T){
 db,err:=Open(filepath.Join(t.TempDir(),"redirects.db"));if err!=nil{t.Fatal(err)};defer db.Close()
 ctx:=context.Background()
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 u:="https://example.com/a"
 if err=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,[]string{u},1);err!=nil{t.Fatal(err)}
 check:=func(want *PageRedirectSnapshot){
  t.Helper()
  got,e:=db.PageRedirectsForURL(id,u);if e!=nil||!reflect.DeepEqual(got,want){t.Fatalf("got %+v want %+v err %v",got,want,e)}
 }
 save:=func(v PageAuditResult){t.Helper();if e:=db.SavePageAudit(ctx,id,v);e!=nil{t.Fatal(e)}}
 save(PageAuditResult{URL:u,Status:200});check(nil)
 if _,err=db.Exec("DROP TABLE page_audit_redirects");err!=nil{t.Fatal(err)}
 if err=db.MigratePageAudit();err!=nil{t.Fatal(err)}
 check(nil)
 loop:=NewPageRedirectSnapshot(sitemap.PageTrace{Loop:true,LoopURL:u,Hops:[]sitemap.RedirectHop{{From:u,To:u,Status:301}}},sitemap.ErrRedirectLoop)
 save(PageAuditResult{URL:u,Error:"loop",Redirects:loop});check(loop)
 direct:=NewPageRedirectSnapshot(sitemap.PageTrace{Status:200,FinalURL:u},nil)
 save(PageAuditResult{URL:u,Status:200,Redirects:direct});check(direct)
 save(PageAuditResult{URL:u,Error:"timeout",Redirects:NewPageRedirectSnapshot(sitemap.PageTrace{},errors.New("timeout"))});check(nil)
 save(PageAuditResult{URL:u,Error:"loop",Redirects:loop});check(loop)
 if err=db.DeleteMonitor(id);err!=nil{t.Fatal(err)}
 var count int
 if err=db.QueryRow("SELECT COUNT(*) FROM page_audit_redirects").Scan(&count);err!=nil||count!=0{t.Fatalf("cascade %d %v",count,err)}
}
