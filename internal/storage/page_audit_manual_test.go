package storage

import (
 "context"
 "database/sql"
 "errors"
 "path/filepath"
 "testing"
 "time"
)

func TestManualPageAuditQueue(t *testing.T){
 path:=filepath.Join(t.TempDir(),"manual.db")
 db,err:=Open(path);if err!=nil{t.Fatal(err)}
 defer func(){db.Close()}()
 ctx:=context.Background()
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 urls:=[]string{"https://example.com/a","https://example.com/b"}
 if err=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,urls,1);err!=nil{t.Fatal(err)}
 if _,err=db.QueuePageAudit(ctx,id,"");!errors.Is(err,ErrPageAuditUnavailable){t.Fatalf("disabled: %v",err)}
 if err=db.ConfigurePageAudit(id,true);err!=nil{t.Fatal(err)}
 for _,u:=range urls{if err=db.SavePageAudit(ctx,id,PageAuditResult{URL:u,Status:200,Title:"old"});err!=nil{t.Fatal(err)}}
 due:=func()[]DuePage{t.Helper();q,e:=db.PageAuditDue(time.Now(),5);if e!=nil{t.Fatal(e)};return q}
 if len(due())!=0{t.Fatal("daily cutoff bypassed without request")}
 if _,err=db.QueuePageAudit(ctx,id,"https://other.example/a");!errors.Is(err,sql.ErrNoRows){t.Fatalf("unknown URL: %v",err)}
 if n,e:=db.QueuePageAudit(ctx,id,"");e!=nil||n!=2{t.Fatalf("queue %d %v",n,e)}
 if n,e:=db.QueuePageAudit(ctx,id,"");e!=nil||n!=0{t.Fatalf("duplicate %d %v",n,e)}
 if _,err=db.QueuePageAudit(ctx,id,urls[1]);err!=nil{t.Fatal(err)}
 if err=db.Close();err!=nil{t.Fatal(err)}
 db,err=Open(path);if err!=nil{t.Fatal(err)}
 q:=due()
 if len(q)!=2||q[0].URL!=urls[1]||q[0].ManualID==0{t.Fatalf("priority/persistence %+v",q)}
 rows,e:=db.PageAuditResults(id,10);if e!=nil||len(rows)!=2||rows[0].Title!="old"{t.Fatalf("old snapshots %+v %v",rows,e)}
 if err=db.SaveQueuedPageAudit(ctx,q[0],PageAuditResult{URL:q[0].URL,Status:200,Title:"new"});err!=nil{t.Fatal(err)}
 if len(due())!=1{t.Fatal("request not acknowledged")}
 if err=db.ConfigurePageAudit(id,false);err!=nil{t.Fatal(err)}
 if len(due())!=0{t.Fatal("disabled queue ran")}
 if ready,e:=db.PageAuditTargetReady(ctx,q[1]);e!=nil||ready{t.Fatalf("disabled target %v %v",ready,e)}
 if err=db.ConfigurePageAudit(id,true);err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,[]string{urls[1]},1);err!=nil{t.Fatal(err)}
 if len(due())!=0{t.Fatal("removed URL remained due")}
 var n int
 if err=db.QueryRow("SELECT COUNT(*) FROM page_audit_manual_queue").Scan(&n);err!=nil||n!=0{t.Fatalf("queue %d %v",n,err)}
}

func TestManualPageAuditAckRollback(t *testing.T){
 db,err:=Open(filepath.Join(t.TempDir(),"rollback.db"));if err!=nil{t.Fatal(err)}
 defer db.Close()
 ctx:=context.Background()
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 u:="https://example.com/a"
 if err=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,[]string{u},1);err!=nil{t.Fatal(err)}
 if err=db.ConfigurePageAudit(id,true);err!=nil{t.Fatal(err)}
 if _,err=db.QueuePageAudit(ctx,id,u);err!=nil{t.Fatal(err)}
 q,err:=db.PageAuditDue(time.Now(),5);if err!=nil||len(q)!=1{t.Fatalf("due %+v %v",q,err)}
 if _,err=db.Exec("CREATE TRIGGER reject_manual_ack BEFORE DELETE ON page_audit_manual_queue BEGIN SELECT RAISE(ABORT,'test failure'); END");err!=nil{t.Fatal(err)}
 if err=db.SaveQueuedPageAudit(ctx,q[0],PageAuditResult{URL:u,Status:200});err==nil{t.Fatal("expected failure")}
 var n int
 if err=db.QueryRow("SELECT COUNT(*) FROM page_audit_results WHERE monitor_id=?",id).Scan(&n);err!=nil||n!=0{t.Fatalf("partial save %d %v",n,err)}
 if err=db.QueryRow("SELECT COUNT(*) FROM page_audit_manual_queue WHERE monitor_id=?",id).Scan(&n);err!=nil||n!=1{t.Fatalf("lost request %d %v",n,err)}
}
