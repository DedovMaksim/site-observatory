package pageaudit

import "testing"

func TestCrawlDirectiveConflicts(t *testing.T){
 u:="https://example.com/a"
 blocked:=CrawlSignal{Status:"blocked"}
 allowed:=CrawlSignal{Status:"allowed"}
 noindex:=RobotsScopeDiagnosis{Combined:RobotsRules{Noindex:true}}
 index:=RobotsScopeDiagnosis{Combined:RobotsRules{Index:true}}
 in:=ConflictInput{URL:u,ResponseURL:u,ResponseKnown:true,HTTPStatus:200,RedirectKnown:true,
  Canonical:&CanonicalDiagnosis{Status:CanonicalSelf,Target:u},
  Robots:&RobotsDiagnosis{All:noindex,Googlebot:noindex,Yandex:index},
  Crawl:CrawlSignals{All:blocked,Googlebot:allowed,Yandex:blocked},
 }
 got:=AnalyzeConflicts(in)
 if got.Incomplete||len(got.Findings)!=2||got.Findings[0].Code!="crawl_block_hides_noindex"||got.Findings[0].Scope!=ScopeAll||got.Findings[1].Code!="crawl_block_with_explicit_index"||got.Findings[1].Scope!=ScopeYandex{t.Fatalf("analysis %+v",got)}
 in.Crawl.All.Incomplete=true
 in.Crawl.Yandex=CrawlSignal{Status:"unknown"}
 if got=AnalyzeConflicts(in);!got.Incomplete||len(got.Findings)!=0{t.Fatalf("uncertain %+v",got)}
}
func TestCrawlBlockAloneDoesNotImplyNoindex(t *testing.T){
 u:="https://example.com/a"
 got:=AnalyzeConflicts(ConflictInput{URL:u,ResponseURL:u,ResponseKnown:true,HTTPStatus:200,
  Canonical:&CanonicalDiagnosis{Status:CanonicalSelf,Target:u},Robots:&RobotsDiagnosis{},
  Crawl:CrawlSignals{Googlebot:CrawlSignal{Status:"blocked"}},
 })
 if len(got.Findings)!=0{t.Fatalf("unexpected index conclusion %+v",got)}
}
func TestCanonicalTargetCrawlConflictWithoutFetch(t *testing.T){
 a,b:="https://example.com/a","https://example.com/b"
 in:=ConflictInput{URL:a,ResponseURL:a,ResponseKnown:true,HTTPStatus:200,
  Canonical:&CanonicalDiagnosis{Status:CanonicalOther,Target:b},
  Target:&ConflictTarget{URL:b,Crawl:CrawlSignals{Googlebot:CrawlSignal{Status:"blocked"},Yandex:CrawlSignal{Status:"allowed"},All:CrawlSignal{Status:"unknown"}}},
 }
 got:=AnalyzeConflicts(in)
 if !got.Incomplete||len(got.Findings)!=1||got.Findings[0]!=(Conflict{Code:"canonical_target_crawl_blocked",Scope:ScopeGooglebot,URL:a,RelatedURL:b}){t.Fatalf("target %+v",got)}
 in.Target.URL="https://example.com/c"
 if got=AnalyzeConflicts(in);len(got.Findings)!=0{t.Fatalf("wrong target %+v",got)}
 in.Target.URL=b
 in.ResponseURL=b
 if got=AnalyzeConflicts(in);len(got.Findings)!=0{t.Fatalf("redirect attribution %+v",got)}
}
func TestCrawlBlockWithUnobservedDirectives(t *testing.T){
 u:="https://example.com/a"
 in:=ConflictInput{URL:u,ResponseURL:u,ResponseKnown:true,HTTPStatus:200,
  Robots:&RobotsDiagnosis{Googlebot:RobotsScopeDiagnosis{OutsideHead:RobotsRules{Noindex:true},Incomplete:true}},
  Crawl:CrawlSignals{Googlebot:CrawlSignal{Status:"blocked"}},
 }
 if got:=AnalyzeConflicts(in);len(got.Findings)!=0{t.Fatalf("outside head %+v",got)}
 in.Robots.Googlebot.Combined.Noindex=true
 in.ResponseKnown=false
 if got:=AnalyzeConflicts(in);len(got.Findings)!=0{t.Fatalf("unobserved %+v",got)}
}
