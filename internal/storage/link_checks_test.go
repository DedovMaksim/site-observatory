package storage

import (
 "context"
 "path/filepath"
 "testing"
 "time"

 "example.com/site-observatory/internal/linkcheck"
 "example.com/site-observatory/internal/pageaudit"
)

func TestLinkCheckLifecycle(t *testing.T){
 db,err:=Open(filepath.Join(t.TempDir(),"linkchecks.db"));if err!=nil{t.Fatal(err)};defer db.Close()
 ctx:=context.Background()
 site:="https://example.com"
 a,b,target:=site+"/a",site+"/b",site+"/target"
 id,err:=db.CreateMonitor("Example",site,60,10,true);if err!=nil{t.Fatal(err)}
 if err=db.ConfigureSitemap(id,true,site+"/sitemap.xml");err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,[]string{a,b},1);err!=nil{t.Fatal(err)}
 if err=db.ConfigurePageAudit(id,true);err!=nil{t.Fatal(err)}
 savePage:=func(source,body string,status int){
  t.Helper()
  v:=PageAuditResult{URL:source,Status:status,IsHTML:true,LinkSiteURL:site}
  if status==200{v.Links=pageaudit.ParseSEOWithLinks(body,nil,site,source).Links}
  if err:=db.SaveQueuedPageAudit(ctx,DuePage{MonitorID:id,SiteURL:site,URL:source},v);err!=nil{t.Fatal(err)}
 }
 html:=`<a href="/target">Target</a><a href="https://external.example/">External</a>`
 savePage(a,html,200);savePage(b,html,200)
 now:=time.Now()
 due:=func(at time.Time,external bool)[]DueLink{
  t.Helper()
  out,err:=db.LinkTargetsDue(ctx,id,at,5,external);if err!=nil{t.Fatal(err)};return out
 }
 check:=func(at time.Time,observation string,code int)DueLink{
  t.Helper()
  q:=due(at,false);if len(q)!=1||q[0].URL!=target{t.Fatal(q)}
  ok,err:=db.SaveLinkCheck(ctx,q[0],linkcheck.Result{URL:target,FinalURL:target,Status:observation,HTTPStatus:code},at)
  if err!=nil||!ok{t.Fatal(ok,err)}
  return q[0]
 }
 read:=func()*LinkCheckState{
  t.Helper()
  got,err:=db.LinkCheckForURL(id,target);if err!=nil||got==nil{t.Fatal(got,err)};return got
 }
 if got:=due(now,true);len(got)!=2{t.Fatal(got)}
 old:=check(now,linkcheck.StatusMissing,404)
 if got:=read();got.Status!=LinkPendingMissing{t.Fatal(got)}
 if len(due(now.Add(time.Minute),false))!=0{t.Fatal("confirmation too early")}
 if ok,err:=db.SaveLinkCheck(ctx,old,linkcheck.Result{URL:target,Status:linkcheck.StatusOK},now.Add(time.Minute));err!=nil||ok{t.Fatal(ok,err)}
 savePage(a,html,200)
 if read().Status!=LinkPendingMissing{t.Fatal("unchanged links lost result")}
 now=now.Add(LinkConfirmationDelay)
 check(now,linkcheck.StatusMissing,410)
 if read().Status!=LinkBroken{t.Fatal("missing not confirmed")}
 now=now.Add(LinkNormalInterval)
 check(now,linkcheck.StatusTemporary,503)
 if read().Status!=linkcheck.StatusTemporary||read().MissingSinceMS!=0{t.Fatal("temporary misclassified")}
 savePage(a,"<p>Removed</p>",200)
 if read().Status!=linkcheck.StatusTemporary{t.Fatal("remaining source lost")}
 savePage(b,"",503)
 if len(due(now.Add(LinkNormalInterval),true))!=0{t.Fatal("stale source scheduled")}
 savePage(b,html,200)
 q:=due(now.Add(LinkNormalInterval),false)
 if len(q)!=1{t.Fatal(q)}
 savePage(b,"<p>Removed</p>",200)
 if got,err:=db.LinkCheckForURL(id,target);err!=nil||got!=nil{t.Fatal(got,err)}
 if ok,err:=db.SaveLinkCheck(ctx,q[0],linkcheck.Result{URL:target,Status:linkcheck.StatusOK},now.Add(LinkNormalInterval));err!=nil||ok{t.Fatal(ok,err)}
}

func TestLinkConfirmationTimingAndRecovery(t *testing.T){
 now:=time.Now()
 obs:=linkcheck.Result{Status:linkcheck.StatusMissing,FinalURL:"https://example.com/a",HTTPStatus:404}
 first:=nextLinkState(nil,obs,now)
 early:=nextLinkState(&first,obs,now.Add(time.Minute))
 if early.Status!=LinkPendingMissing||early.MissingSinceMS!=first.MissingSinceMS{t.Fatal(early)}
 confirmed:=nextLinkState(&early,obs,now.Add(LinkConfirmationDelay))
 if confirmed.Status!=LinkBroken{t.Fatal(confirmed)}
 obs.FinalURL="https://example.com/b"
 changed:=nextLinkState(&confirmed,obs,now.Add(LinkNormalInterval))
 if changed.Status!=LinkPendingMissing{t.Fatal(changed)}
 obs.Status=linkcheck.StatusOK
 recovered:=nextLinkState(&changed,obs,now.Add(LinkNormalInterval+LinkConfirmationDelay))
 if recovered.Status!=linkcheck.StatusOK||recovered.MissingSinceMS!=0{t.Fatal(recovered)}
}
