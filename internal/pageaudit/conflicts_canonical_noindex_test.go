package pageaudit

import "testing"

func TestCanonicalNoindexConflicts(t *testing.T){
 a,b:="https://example.com/a","https://example.com/b"
 blocked:=RobotsScopeDiagnosis{Combined:RobotsRules{Noindex:true},IndexStatus:"blocked"}
 in:=ConflictInput{URL:a,ResponseURL:a,ResponseKnown:true,HTTPStatus:200,RedirectKnown:true,
  Canonical:&CanonicalDiagnosis{Status:CanonicalOther,Target:b},
  Robots:&RobotsDiagnosis{Googlebot:blocked},
  Target:&ConflictTarget{URL:b,HTTPKnown:true,HTTPStatus:200,RedirectKnown:true,Robots:&RobotsDiagnosis{Yandex:blocked},Crawl:CrawlSignals{All:CrawlSignal{Status:"allowed"},Googlebot:CrawlSignal{Status:"allowed"},Yandex:CrawlSignal{Status:"allowed"}}},
  Crawl:CrawlSignals{All:CrawlSignal{Status:"allowed"},Googlebot:CrawlSignal{Status:"allowed"},Yandex:CrawlSignal{Status:"allowed"}},
 }
 got:=AnalyzeConflicts(in)
 if got.Incomplete||len(got.Findings)!=2||got.Findings[0]!=(Conflict{Code:"canonical_source_noindex",Scope:ScopeGooglebot,URL:a,RelatedURL:b})||got.Findings[1]!=(Conflict{Code:"canonical_target_noindex",Scope:ScopeYandex,URL:a,RelatedURL:b}){t.Fatalf("analysis %+v",got)}
 in.Target.Crawl.Googlebot=CrawlSignal{Status:"unknown"}
 if partial:=AnalyzeConflicts(in);!partial.Incomplete||len(partial.Findings)!=2{t.Fatalf("partial crawl evidence %+v",partial)}
 in.Target.Crawl.Googlebot=CrawlSignal{Status:"allowed"}
 in.Robots=&RobotsDiagnosis{All:blocked,Googlebot:blocked,Yandex:blocked}
 got=AnalyzeConflicts(in)
 if len(got.Findings)!=2||got.Findings[0].Scope!=ScopeAll{t.Fatalf("generic %+v",got)}
 in.Canonical=&CanonicalDiagnosis{Status:CanonicalSelf,Target:a}
 if got=AnalyzeConflicts(in);len(got.Findings)!=0{t.Fatalf("intentional self canonical %+v",got)}
}
func TestCanonicalNoindexTargetEvidence(t *testing.T){
 a,b:="https://example.com/a","https://example.com/b"
 blocked:=RobotsScopeDiagnosis{Combined:RobotsRules{Noindex:true}}
 for _,target:=range []*ConflictTarget{
  nil,
  {URL:"https://example.com/c",HTTPKnown:true,HTTPStatus:200,RedirectKnown:true,Robots:&RobotsDiagnosis{All:blocked}},
  {URL:b,HTTPKnown:true,HTTPStatus:404,RedirectKnown:true,Robots:&RobotsDiagnosis{All:blocked}},
  {URL:b,HTTPKnown:true,HTTPStatus:200,RedirectKnown:true,Redirect:true,Robots:&RobotsDiagnosis{All:blocked}},
  {URL:b,HTTPKnown:true,HTTPStatus:200,RedirectKnown:false,Robots:&RobotsDiagnosis{All:blocked}},
  {URL:b,HTTPKnown:true,HTTPStatus:200,RedirectKnown:true},
 }{
  got:=AnalyzeConflicts(ConflictInput{URL:a,ResponseURL:a,ResponseKnown:true,HTTPStatus:200,Canonical:&CanonicalDiagnosis{Status:CanonicalOther,Target:b},Robots:&RobotsDiagnosis{},Target:target})
  if !got.Incomplete{t.Fatalf("target %+v analysis %+v",target,got)}
  for _,f:=range got.Findings{if f.Code=="canonical_target_noindex"{t.Fatalf("unconfirmed noindex: %+v",got)}}
 }
}
func TestCanonicalNoindexOutsideHeadNotConfirmed(t *testing.T){
 a,b:="https://example.com/a","https://example.com/b"
 r:=RobotsScopeDiagnosis{OutsideHead:RobotsRules{Noindex:true},Incomplete:true,IndexStatus:"unknown"}
 got:=AnalyzeConflicts(ConflictInput{URL:a,ResponseURL:a,ResponseKnown:true,HTTPStatus:200,Canonical:&CanonicalDiagnosis{Status:CanonicalOther,Target:b},Robots:&RobotsDiagnosis{All:r,Incomplete:true}})
 if !got.Incomplete||len(got.Findings)!=0{t.Fatalf("outside head %+v",got)}
}
