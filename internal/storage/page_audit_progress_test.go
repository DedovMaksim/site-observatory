package storage

import (
 "context"
 "path/filepath"
 "testing"
 "time"
)

func TestManualPageAuditProgress(t *testing.T){
 path:=filepath.Join(t.TempDir(),"progress.db")
 db,err:=Open(path);if err!=nil{t.Fatal(err)}
 defer func(){db.Close()}()
 ctx:=context.Background()
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 urls:=[]string{"https://example.com/a","https://example.com/b","https://example.com/c"}
 if err=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,urls,1);err!=nil{t.Fatal(err)}
 if err=db.ConfigurePageAudit(id,true);err!=nil{t.Fatal(err)}
 check:=func(total,completed,skipped,pending int,paused,full bool){
  t.Helper()
  p,e:=db.PageAuditManualProgress(id)
  if e!=nil||p.Total!=total||p.Completed!=completed||p.Skipped!=skipped||p.Pending!=pending||p.Paused!=paused||p.FullSite!=full{t.Fatalf("progress %+v %v",p,e)}
  if total>0&&(p.StartedAt==""||(pending==0)!=(p.FinishedAt!="")){t.Fatalf("timestamps %+v",p)}
 }
 check(0,0,0,0,false,false)
 if _,err=db.QueuePageAudit(ctx,id,urls[0]);err!=nil{t.Fatal(err)}
 check(1,0,0,1,false,false)
 if _,err=db.QueuePageAudit(ctx,id,"");err!=nil{t.Fatal(err)}
 check(3,0,0,3,false,true)
 q,err:=db.PageAuditDue(time.Now(),5);if err!=nil||len(q)!=3{t.Fatalf("due %+v %v",q,err)}
 if err=db.SaveQueuedPageAudit(ctx,q[0],PageAuditResult{URL:q[0].URL,Status:503});err!=nil{t.Fatal(err)}
 check(3,1,0,2,false,true)
 if n,e:=db.QueuePageAudit(ctx,id,"");e!=nil||n!=0{t.Fatalf("duplicate batch %d %v",n,e)}
 check(3,1,0,2,false,true)
 if err=db.Close();err!=nil{t.Fatal(err)}
 db,err=Open(path);if err!=nil{t.Fatal(err)}
 check(3,1,0,2,false,true)
 if err=db.ConfigurePageAudit(id,false);err!=nil{t.Fatal(err)}
 check(3,1,0,2,true,true)
 if err=db.ConfigurePageAudit(id,true);err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,[]string{q[0].URL,q[1].URL},1);err!=nil{t.Fatal(err)}
 check(3,1,1,1,false,true)
 if err=db.SaveQueuedPageAudit(ctx,q[1],PageAuditResult{URL:q[1].URL,Status:200});err!=nil{t.Fatal(err)}
 check(3,2,1,0,false,true)
 if _,err=db.QueuePageAudit(ctx,id,q[0].URL);err!=nil{t.Fatal(err)}
 check(1,0,0,1,false,false)
 if err=db.DeleteMonitor(id);err!=nil{t.Fatal(err)}
 check(0,0,0,0,false,false)
}
