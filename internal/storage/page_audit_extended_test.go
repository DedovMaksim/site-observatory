package storage

import (
 "context"
 "path/filepath"
 "testing"
)

func TestPageAuditExtendedMigrationAndSnapshots(t *testing.T) {
 path:=filepath.Join(t.TempDir(),"extended.db")
 db,err:=Open(path);if err!=nil{t.Fatal(err)}
 defer func(){db.Close()}()
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 ctx:=context.Background()
 url:="https://example.com/a"
 if err=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,[]string{url},1);err!=nil{t.Fatal(err)}
 // Simulate an existing pre-upgrade row and absent extension table.
 if err=db.SavePageAudit(ctx,id,PageAuditResult{URL:url,Status:200,Title:"Old"});err!=nil{t.Fatal(err)}
 if _,err=db.Exec("DROP TABLE page_audit_extended");err!=nil{t.Fatal(err)}
 if err=db.Close();err!=nil{t.Fatal(err)}
 db,err=Open(path);if err!=nil{t.Fatal(err)}
 check:=func(want bool,description string,counts [6]int){
  t.Helper()
  rows,e:=db.PageAuditResults(id,10)
  if e!=nil||len(rows)!=1{t.Fatalf("results %+v %v",rows,e)}
  p,e:=db.PageAuditFiltered(PageAuditFilter{MonitorID:id,Status:"all"})
  if e!=nil||len(p.Results)!=1{t.Fatalf("filtered %+v %v",p,e)}
  for _,v:=range []PageAuditResult{rows[0],p.Results[0]}{
   if v.ExtendedKnown!=want||v.Description!=description||v.HeadingCounts!=counts{t.Fatalf("snapshot %+v",v)}
  }
 }
 check(false,"",[6]int{})
 v:=PageAuditResult{URL:url,Status:200,IsHTML:true,ExtendedKnown:true,Title:"Old",Description:"Описание",DescriptionCount:1,DescriptionLength:8,H1:"Заголовок",HeadingCounts:[6]int{1,2,3},EmptyHeadings:1,HeadingLevelSkips:2}
 if err=db.SavePageAudit(ctx,id,v);err!=nil{t.Fatal(err)}
 check(true,v.Description,v.HeadingCounts)
 rows,err:=db.PageAuditResults(id,10);if err!=nil{t.Fatal(err)}
 got:=rows[0]
 if got.DescriptionCount!=1||got.DescriptionLength!=8||got.H1!=v.H1||got.EmptyHeadings!=1||got.HeadingLevelSkips!=2{t.Fatalf("lost fields %+v",got)}
 if err=db.MigratePageAudit();err!=nil{t.Fatal(err)}
 check(true,v.Description,v.HeadingCounts)
 // A valid empty HTML result is distinct from an unknown one.
 v=PageAuditResult{URL:url,Status:200,IsHTML:true,ExtendedKnown:true}
 if err=db.SavePageAudit(ctx,id,v);err!=nil{t.Fatal(err)}
 check(true,"",[6]int{})
 v.Status=503
 if err=db.SavePageAudit(ctx,id,v);err!=nil{t.Fatal(err)}
 check(false,"",[6]int{})
 v.Status=200
 if err=db.SavePageAudit(ctx,id,v);err!=nil{t.Fatal(err)}
 if err=db.DeleteMonitor(id);err!=nil{t.Fatal(err)}
 var n int
 if err=db.QueryRow("SELECT COUNT(*) FROM page_audit_extended").Scan(&n);err!=nil||n!=0{t.Fatalf("cascade count %d %v",n,err)}
}
