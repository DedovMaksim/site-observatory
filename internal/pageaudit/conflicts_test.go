package pageaudit

import "testing"

func TestConflictArchitecture(t *testing.T){
 u:="https://example.com/a"
 in:=ConflictInput{URL:u,ResponseURL:u,ResponseKnown:true,HTTPStatus:200,RedirectKnown:true,
  Canonical:&CanonicalDiagnosis{Status:CanonicalConflict},
  Robots:&RobotsDiagnosis{Googlebot:RobotsScopeDiagnosis{IndexConflict:true},Yandex:RobotsScopeDiagnosis{FollowConflict:true}},
  Crawl:CrawlSignals{All:CrawlSignal{Status:"allowed"},Googlebot:CrawlSignal{Status:"allowed"},Yandex:CrawlSignal{Status:"allowed"}},
 }
 got:=AnalyzeConflicts(in)
 if got.Incomplete||len(got.Findings)!=3{t.Fatalf("analysis %+v",got)}
 if got.Findings[0].Code!="canonical_conflicting_targets"||got.Findings[1].Scope!=ScopeGooglebot||got.Findings[2].Scope!=ScopeYandex{t.Fatalf("findings %+v",got.Findings)}
 in.ResponseURL="https://example.com/b"
 got=AnalyzeConflicts(in)
 if !got.Incomplete||len(got.Findings)!=0{t.Fatalf("redirect attribution %+v",got)}
 in.ResponseURL=u;in.HTTPStatus=503
 got=AnalyzeConflicts(in)
 if !got.Incomplete||len(got.Findings)!=0{t.Fatalf("failed response %+v",got)}
}
func TestConflictUnknownIsNotClean(t *testing.T){
 got:=AnalyzeConflicts(ConflictInput{URL:"https://example.com/a"})
 if !got.Incomplete||got.Findings==nil||len(got.Findings)!=0{t.Fatalf("unknown %+v",got)}
}
func TestConflictDeduplication(t *testing.T){
 c:=conflictContext{input:ConflictInput{URL:"https://example.com/a"}}
 c.add("x",ScopeGooglebot,"")
 c.add("x",ScopeGooglebot,"")
 c.add("x",ScopeYandex,"")
 if len(c.result.Findings)!=2{t.Fatalf("deduplication %+v",c.result)}
}
