package pageaudit

import "testing"

func TestSitemapDirectiveConflicts(t *testing.T){
 a,b:="https://example.com/a","https://example.com/b"
 blocked:=RobotsScopeDiagnosis{Combined:RobotsRules{Noindex:true}}
 in:=ConflictInput{URL:a,ResponseURL:a,ResponseKnown:true,HTTPStatus:200,InSitemap:true,RedirectKnown:true,
  Canonical:&CanonicalDiagnosis{Status:CanonicalOther,Target:b},
  Robots:&RobotsDiagnosis{Googlebot:blocked},
  Crawl:CrawlSignals{All:CrawlSignal{Status:"allowed"},Googlebot:CrawlSignal{Status:"allowed"},Yandex:CrawlSignal{Status:"blocked"}},
 }
 got:=AnalyzeConflicts(in)
 want:=map[string]ConflictScope{"sitemap_crawl_blocked":ScopeYandex,"sitemap_noindex":ScopeGooglebot,"sitemap_noncanonical":ScopePage}
 for _,f:=range got.Findings{
  if scope,ok:=want[f.Code];ok{
   if f.Scope!=scope{t.Fatalf("scope %+v",f)}
   delete(want,f.Code)
  }
 }
 if len(want)!=0{t.Fatalf("missing %+v in %+v",want,got)}
 in.InSitemap=false
 for _,f:=range AnalyzeConflicts(in).Findings{
  if len(f.Code)>=8&&f.Code[:8]=="sitemap_"{t.Fatalf("not a sitemap member %+v",f)}
 }
}
func TestSitemapSelfCanonicalNoindex(t *testing.T){
 a:="https://example.com/a"
 r:=RobotsScopeDiagnosis{Combined:RobotsRules{Noindex:true}}
 in:=ConflictInput{URL:a,ResponseURL:a,ResponseKnown:true,HTTPStatus:200,InSitemap:true,
  Canonical:&CanonicalDiagnosis{Status:CanonicalSelf,Target:a},
  Robots:&RobotsDiagnosis{All:r,Googlebot:r,Yandex:r},
 }
 got:=AnalyzeConflicts(in)
 if len(got.Findings)!=1||got.Findings[0].Code!="sitemap_noindex"||got.Findings[0].Scope!=ScopeAll{t.Fatalf("analysis %+v",got)}
}
func TestSitemapRedirectAndHTTP(t *testing.T){
 a,b:="https://example.com/a","https://example.com/b"
 for _,tc:=range []struct{name string;status int;final string;known,redirect,loop,limit bool;code string}{
  {"direct error",404,a,true,false,false,false,"sitemap_http_error"},
  {"redirect",200,b,true,true,false,false,"sitemap_redirect"},
  {"redirect to error",404,b,true,true,false,false,"sitemap_redirect"},
  {"loop",0,"",false,true,true,false,"sitemap_redirect_loop"},
  {"limit",0,"",false,true,false,true,"sitemap_redirect_limit"},
  {"unknown",0,"",false,false,false,false,""},
  {"direct ok",200,a,true,false,false,false,""},
 }{
  t.Run(tc.name,func(t *testing.T){
   in:=ConflictInput{URL:a,ResponseURL:tc.final,ResponseKnown:tc.known,HTTPStatus:tc.status,InSitemap:true,RedirectKnown:true,Redirected:tc.redirect,RedirectLoop:tc.loop,RedirectLimit:tc.limit}
   got:=AnalyzeConflicts(in)
   if tc.code==""{if len(got.Findings)!=0{t.Fatalf("unexpected %+v",got)};return}
   if len(got.Findings)!=1||got.Findings[0].Code!=tc.code{t.Fatalf("analysis %+v",got)}
  })
 }
}
func TestSitemapUnknownCrawlNotConflict(t *testing.T){
 in:=ConflictInput{URL:"https://example.com/a",InSitemap:true,Crawl:CrawlSignals{All:CrawlSignal{Status:"blocked",Incomplete:true}}}
 got:=AnalyzeConflicts(in)
 if !got.Incomplete||len(got.Findings)!=0{t.Fatalf("analysis %+v",got)}
}
