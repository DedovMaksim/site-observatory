package storage

import (
 "context"
 "path/filepath"
 "testing"
 "time"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/sitemap"
)

func TestStoredPotentialIndexability(t *testing.T){
 db,err:=Open(filepath.Join(t.TempDir(),"potential.db"));if err!=nil{t.Fatal(err)};defer db.Close()
 ctx:=context.Background()
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 a,b,c:="https://example.com/a","https://example.com/b","https://example.com/c"
 if err=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,[]string{a,b,c},1);err!=nil{t.Fatal(err)}
 if err=db.ConfigureRobots(id,true);err!=nil{t.Fatal(err)}
 recordRules:=func(content string){t.Helper();if e:=db.RecordRobotsForSite(ctx,id,"https://example.com",content);e!=nil{t.Fatal(e)}}
 recordRules("User-agent: *\nAllow: /")
 save:=func(v PageAuditResult){t.Helper();if e:=db.SavePageAudit(ctx,id,v);e!=nil{t.Fatal(e)}}
 normal:=pageaudit.RobotsScopeDiagnosis{IndexStatus:"unspecified"}
 blocked:=pageaudit.RobotsScopeDiagnosis{IndexStatus:"blocked",Combined:pageaudit.RobotsRules{Noindex:true},IndexRestrictionSource:"http"}
 good:=PageAuditResult{URL:a,Status:200,Redirects:NewPageRedirectSnapshot(sitemap.PageTrace{Status:200,FinalURL:a},nil),Indexability:&PageIndexability{
  ResponseURL:a,Canonical:pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalSelf,Target:a},
  Robots:&pageaudit.RobotsDiagnosis{HeaderKnown:true,HTMLKnown:true,All:normal,Googlebot:normal,Yandex:blocked},
 }}
 save(good)
 save(PageAuditResult{URL:b,Status:200,Noindex:true})
 get:=func(now time.Time)map[string]PageConflictObservation{t.Helper();v,e:=db.PageConflictObservations(ctx,id,now);if e!=nil{t.Fatal(e)};return v}
 first:=get(time.Now())
 if len(first)!=3||first[a].Potential.Googlebot.Status!=pageaudit.PotentialIndexable||first[a].Potential.Yandex.Status!=pageaudit.PotentialNoindex||first[b].Potential.Googlebot.Status!=pageaudit.PotentialUnknown||first[c].Potential.Googlebot.Status!=pageaudit.PotentialUnknown{t.Fatalf("initial %+v",first)}
 if first[a].Potential.Googlebot.Incomplete||!first[b].Potential.Googlebot.Incomplete||!first[c].Potential.Googlebot.Incomplete{t.Fatal("completeness")}
 recordRules("User-agent: Googlebot\nDisallow: /a\nUser-agent: *\nAllow: /")
 second:=get(time.Now())
 if second[a].Potential.Googlebot.Status!=pageaudit.PotentialCrawlBlocked||second[a].Potential.Yandex.Status!=pageaudit.PotentialNoindex||second[a].CheckedAt!=first[a].CheckedAt{t.Fatalf("changed robots %+v",second[a])}
 stale:=get(time.Now().Add(25*time.Hour))
 if stale[a].Potential.Googlebot.Status!=pageaudit.PotentialUnknown||!stale[a].Potential.Googlebot.Incomplete{t.Fatalf("stale robots %+v",stale[a])}
 save(PageAuditResult{URL:a,Error:"timeout"})
 failed:=get(time.Now())
 if failed[a].Potential.Googlebot.Status!=pageaudit.PotentialUnavailable||failed[a].Potential.Yandex.Status!=pageaudit.PotentialUnavailable{t.Fatalf("failed %+v",failed[a])}
 if failed[a].Input.Robots!=nil||failed[a].Input.Canonical!=nil{t.Fatal("stale metadata after failure")}
 recordRules("User-agent: *\nAllow: /")
 save(good)
 recovered:=get(time.Now())
 if recovered[a].Potential.Googlebot.Status!=pageaudit.PotentialIndexable||recovered[a].Potential.Yandex.Status!=pageaudit.PotentialNoindex{t.Fatalf("recovered %+v",recovered[a])}
 if err=db.RecordSitemap(ctx,id,[]string{a,c},1);err!=nil{t.Fatal(err)}
 final:=get(time.Now())
 if len(final)!=2{t.Fatalf("removed sitemap member %+v",final)}
 if _,ok:=final[b];ok{t.Fatal("removed member still present")}
}
