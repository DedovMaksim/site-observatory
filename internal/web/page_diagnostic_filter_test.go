package web

import (
 "testing"
 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/storage"
)
func TestPageDiagnosticFilters(t *testing.T){
 row:=storage.PageConflictObservation{CheckedAt:"checked",Potential:pageaudit.PotentialIndexability{Googlebot:pageaudit.PotentialIndexDecision{Status:pageaudit.PotentialNoindex},Yandex:pageaudit.PotentialIndexDecision{Status:pageaudit.PotentialIndexable}},Analysis:pageaudit.ConflictAnalysis{Findings:[]pageaudit.Conflict{{Code:"sitemap_noindex",Scope:pageaudit.ScopeGooglebot}}}}
 rows:=map[string]storage.PageConflictObservation{"a":row,"b":{}}
 for _,tc:=range []struct{f pageDiagnosticFilter;want int}{
 {pageDiagnosticFilter{Bot:"googlebot",Status:"noindex",Severity:"critical"},1},
 {pageDiagnosticFilter{Bot:"yandex",Status:"indexable",Severity:"critical"},0},
 {pageDiagnosticFilter{Bot:"yandex",Status:"indexable"},1},
 {pageDiagnosticFilter{Status:"noindex"},1},
 }{if !tc.f.valid()||len(tc.f.matches(rows))!=tc.want{t.Fatal(tc)}}
 if (pageDiagnosticFilter{Bot:"bad"}).valid(){t.Fatal("invalid bot")}
}
