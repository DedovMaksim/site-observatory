package storage

import (
 "context"
 "path/filepath"
 "testing"
 "time"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/sitemap"
)

func TestPageConflictObservations(t *testing.T){
 db,err:=Open(filepath.Join(t.TempDir(),"conflicts.db"));if err!=nil{t.Fatal(err)};defer db.Close()
 ctx:=context.Background()
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 a,b,c:="https://example.com/a","https://example.com/b","https://example.com/c"
 if err=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,[]string{a,b,c},1);err!=nil{t.Fatal(err)}
 if err=db.ConfigureRobots(id,true);err!=nil{t.Fatal(err)}
 if err=db.RecordRobotsForSite(ctx,id,"https://example.com","User-agent: *\nAllow: /");err!=nil{t.Fatal(err)}
 save:=func(v PageAuditResult){t.Helper();if e:=db.SavePageAudit(ctx,id,v);e!=nil{t.Fatal(e)}}
 direct:=func(raw string)*PageRedirectSnapshot{return NewPageRedirectSnapshot(sitemap.PageTrace{Status:200,FinalURL:raw},nil)}
 save(PageAuditResult{URL:a,Status:200,Redirects:direct(a),Indexability:&PageIndexability{ResponseURL:a,Canonical:pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalOther,Target:b},Robots:&pageaudit.RobotsDiagnosis{}}})
 get:=func()map[string]PageConflictObservation{t.Helper();out,e:=db.PageConflictObservations(ctx,id,time.Now());if e!=nil{t.Fatal(e)};return out}
 has:=func(v PageConflictObservation,code string,scope pageaudit.ConflictScope)bool{
  for _,f:=range v.Analysis.Findings{if f.Code==code&&f.Scope==scope{return true}}
  return false
 }
 first:=get()
 if len(first)!=3||!first[a].Analysis.Incomplete||!first[c].Analysis.Incomplete||first[c].CheckedAt!=""{t.Fatalf("initial %+v",first)}
 if has(first[a],"canonical_target_noindex",pageaudit.ScopeGooglebot){t.Fatal("unobserved target")}
 blocked:=pageaudit.RobotsScopeDiagnosis{Combined:pageaudit.RobotsRules{Noindex:true},IndexStatus:"blocked"}
 save(PageAuditResult{URL:b,Status:200,Redirects:direct(b),Indexability:&PageIndexability{ResponseURL:b,Canonical:pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalSelf,Target:b},Robots:&pageaudit.RobotsDiagnosis{Googlebot:blocked}}})
 second:=get()
 if !has(second[a],"canonical_target_noindex",pageaudit.ScopeGooglebot)||!has(second[b],"sitemap_noindex",pageaudit.ScopeGooglebot)||second[a].CheckedAt!=first[a].CheckedAt{t.Fatalf("updated %+v",second)}
 if err=db.RecordRobotsForSite(ctx,id,"https://example.com","User-agent: Googlebot\nDisallow: /b");err!=nil{t.Fatal(err)}
 third:=get()
 if !has(third[a],"canonical_target_crawl_blocked",pageaudit.ScopeGooglebot)||!has(third[b],"sitemap_crawl_blocked",pageaudit.ScopeGooglebot){t.Fatalf("robots %+v",third)}
 loop:=NewPageRedirectSnapshot(sitemap.PageTrace{Loop:true,LoopURL:b,Hops:[]sitemap.RedirectHop{{From:b,To:b,Status:301}}},sitemap.ErrRedirectLoop)
 save(PageAuditResult{URL:b,Error:"loop",Redirects:loop})
 fourth:=get()
 if !has(fourth[a],"canonical_target_redirect_loop",pageaudit.ScopePage)||has(fourth[a],"canonical_target_noindex",pageaudit.ScopeGooglebot)||!has(fourth[b],"sitemap_redirect_loop",pageaudit.ScopePage){t.Fatalf("loop %+v",fourth)}
 if err=db.RecordSitemap(ctx,id,[]string{a,c},1);err!=nil{t.Fatal(err)}
 fifth:=get()
 if len(fifth)!=2||has(fifth[a],"canonical_target_redirect_loop",pageaudit.ScopePage)||!has(fifth[a],"canonical_target_crawl_blocked",pageaudit.ScopeGooglebot){t.Fatalf("removed %+v",fifth)}
}
func TestConflictObservationsLegacyAndHTTPError(t *testing.T){
 db,err:=Open(filepath.Join(t.TempDir(),"legacy.db"));if err!=nil{t.Fatal(err)};defer db.Close()
 ctx:=context.Background()
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 a,b:="https://example.com/a","https://example.com/b"
 if err=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,[]string{a,b},1);err!=nil{t.Fatal(err)}
 if err=db.SavePageAudit(ctx,id,PageAuditResult{URL:a,Status:200,Noindex:true});err!=nil{t.Fatal(err)}
 if err=db.SavePageAudit(ctx,id,PageAuditResult{URL:b,Status:404,Redirects:NewPageRedirectSnapshot(sitemap.PageTrace{Status:404,FinalURL:b},nil)});err!=nil{t.Fatal(err)}
 got,err:=db.PageConflictObservations(ctx,id,time.Now())
 if err!=nil||!got[a].Analysis.Incomplete||len(got[a].Analysis.Findings)!=0||len(got[b].Analysis.Findings)!=1||got[b].Analysis.Findings[0].Code!="sitemap_http_error"{t.Fatalf("observations %+v %v",got,err)}
}
