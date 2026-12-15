package storage

import (
 "context"
 "path/filepath"
 "reflect"
 "testing"

 "example.com/site-observatory/internal/pageaudit"
)

func TestPageIndexabilitySnapshots(t *testing.T){
 path:=filepath.Join(t.TempDir(),"indexability.db")
 db,err:=Open(path);if err!=nil{t.Fatal(err)}
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 ctx:=context.Background()
 u:="https://example.com/a"
 if err=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,[]string{u},1);err!=nil{t.Fatal(err)}
 v:=PageAuditResult{URL:u,Status:200,Title:"Old"}
 if err=db.SavePageAudit(ctx,id,v);err!=nil{t.Fatal(err)}
 if _,err=db.Exec("DROP TABLE page_audit_robots_diagnostics");err!=nil{t.Fatal(err)}
 if _,err=db.Exec("DROP TABLE page_audit_indexability");err!=nil{t.Fatal(err)}
 if err=db.Close();err!=nil{t.Fatal(err)}
 db,err=Open(path);if err!=nil{t.Fatal(err)}
 defer db.Close()
 check:=func(want *PageIndexability){
  t.Helper()
  got,e:=db.PageIndexabilityForURL(id,u)
  if e!=nil||(got==nil)!=(want==nil){t.Fatalf("snapshot %+v %v",got,e)}
  if want!=nil&&!reflect.DeepEqual(got,want){t.Fatalf("snapshot %+v want %+v",got,want)}
 }
 check(nil)
 v.Indexability=&PageIndexability{ResponseURL:"https://example.com/final",Canonical:pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalSelf,Target:"https://example.com/final",HTMLCount:1}}
 if err=db.SavePageAudit(ctx,id,v);err!=nil{t.Fatal(err)}
 check(v.Indexability)
 if err=db.MigratePageAudit();err!=nil{t.Fatal(err)}
 check(v.Indexability)
 // Canonical-only snapshots remain readable, then acquire robots on recrawl.
 rules:=pageaudit.DiagnoseRobots(pageaudit.ParseSEO("<meta name=robots content=index>",nil),true,true,true)
 v.Indexability.Robots=&rules
 if err=db.SavePageAudit(ctx,id,v);err!=nil{t.Fatal(err)}
 check(v.Indexability)
 if _,err=db.Exec("DROP TABLE page_audit_robots_diagnostics");err!=nil{t.Fatal(err)}
 if err=db.MigratePageAudit();err!=nil{t.Fatal(err)}
 v.Indexability.Robots=nil
 check(v.Indexability)
 v.Indexability.Robots=&rules
 if err=db.SavePageAudit(ctx,id,v);err!=nil{t.Fatal(err)}
 check(v.Indexability)
 v.Status=503
 if err=db.SavePageAudit(ctx,id,v);err!=nil{t.Fatal(err)}
 check(nil)
 var count int
 if err=db.QueryRow("SELECT COUNT(*) FROM page_audit_robots_diagnostics").Scan(&count);err!=nil||count!=0{t.Fatalf("stale robots %d %v",count,err)}
 v.Status=200
 if err=db.SavePageAudit(ctx,id,v);err!=nil{t.Fatal(err)}
 check(v.Indexability)
 if err=db.DeleteMonitor(id);err!=nil{t.Fatal(err)}
 var n int
 if err=db.QueryRow("SELECT COUNT(*) FROM page_audit_indexability").Scan(&n);err!=nil||n!=0{t.Fatalf("cascade %d %v",n,err)}
}
