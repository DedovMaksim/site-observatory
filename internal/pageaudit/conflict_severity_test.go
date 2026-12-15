package pageaudit

import "testing"

func TestConflictSeverityPolicy(t *testing.T){
 for _,tc:=range []struct{code string;severity ConflictSeverity}{
  {"canonical_target_noindex",SeverityCritical},
  {"canonical_target_redirect_loop",SeverityCritical},
  {"sitemap_noindex",SeverityCritical},
  {"sitemap_redirect_loop",SeverityCritical},
  {"sitemap_http_error",SeverityCritical},
  {"canonical_conflicting_targets",SeverityWarning},
  {"robots_index_conflict",SeverityWarning},
  {"canonical_source_noindex",SeverityWarning},
  {"crawl_block_hides_noindex",SeverityWarning},
  {"crawl_block_with_explicit_index",SeverityWarning},
  {"canonical_target_crawl_blocked",SeverityWarning},
  {"canonical_target_redirect",SeverityWarning},
  {"canonical_target_redirect_limit",SeverityWarning},
  {"sitemap_crawl_blocked",SeverityWarning},
  {"sitemap_noncanonical",SeverityWarning},
  {"sitemap_redirect",SeverityWarning},
  {"sitemap_redirect_limit",SeverityWarning},
  {"robots_follow_conflict",SeverityInfo},
  {"future_rule",SeverityUnknown},
 }{
  if got:=(Conflict{Code:tc.code}).Severity();got!=tc.severity{t.Fatalf("%s: %s want %s",tc.code,got,tc.severity)}
 }
}
func TestConflictSeveritySummary(t *testing.T){
 for _,tc:=range []struct{codes []string;want ConflictSeveritySummary}{
  {nil,ConflictSeveritySummary{Highest:SeverityNone}},
  {[]string{"robots_follow_conflict"},ConflictSeveritySummary{Info:1,Highest:SeverityInfo}},
  {[]string{"future_rule","robots_follow_conflict"},ConflictSeveritySummary{Unknown:1,Info:1,Highest:SeverityUnknown}},
  {[]string{"sitemap_redirect","future_rule"},ConflictSeveritySummary{Warning:1,Unknown:1,Highest:SeverityWarning}},
  {[]string{"sitemap_noindex","robots_follow_conflict","sitemap_redirect","sitemap_redirect","future_rule"},ConflictSeveritySummary{Critical:1,Warning:2,Info:1,Unknown:1,Highest:SeverityCritical}},
 }{
  var findings []Conflict
  for _,code:=range tc.codes{findings=append(findings,Conflict{Code:code})}
  if got:=SummarizeConflictSeverity(findings);got!=tc.want{t.Fatalf("%v: %+v want %+v",tc.codes,got,tc.want)}
 }
}
func TestConflictAnalysisSeverity(t *testing.T){
 u:="https://example.com/a"
 r:=RobotsScopeDiagnosis{Combined:RobotsRules{Noindex:true},FollowConflict:true}
 got:=AnalyzeConflicts(ConflictInput{URL:u,ResponseURL:u,ResponseKnown:true,HTTPStatus:200,InSitemap:true,Canonical:&CanonicalDiagnosis{Status:CanonicalSelf,Target:u},Robots:&RobotsDiagnosis{Googlebot:r}})
 if !got.Incomplete||len(got.Findings)!=2||got.Severity!=(ConflictSeveritySummary{Critical:1,Info:1,Highest:SeverityCritical}){t.Fatalf("analysis %+v",got)}
 unknown:=AnalyzeConflicts(ConflictInput{})
 if !unknown.Incomplete||unknown.Severity.Highest!=SeverityNone{t.Fatalf("missing evidence %+v",unknown)}
}
