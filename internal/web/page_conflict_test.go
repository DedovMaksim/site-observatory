package web

import (
 "bytes"
 "html/template"
 "strings"
 "testing"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/storage"
)
func TestConflictDetailRendering(t *testing.T){
 tpl,e:=template.New("base").ParseFS(assets,"templates/seo-conflict-detail.html");if e!=nil{t.Fatal(e)}
 render:=func(v conflictDetailView)string{t.Helper();var b bytes.Buffer;if e:=tpl.ExecuteTemplate(&b,"seo-conflict-detail.html",v);e!=nil{t.Fatal(e)};return b.String()}
 findings:=[]pageaudit.Conflict{{Code:"robots_follow_conflict",Scope:pageaudit.ScopeAll},{Code:"sitemap_noindex",Scope:pageaudit.ScopeGooglebot}}
 row:=storage.PageConflictObservation{Analysis:pageaudit.ConflictAnalysis{Findings:findings,Severity:pageaudit.SummarizeConflictSeverity(findings),Incomplete:true},Potential:pageaudit.PotentialIndexability{Googlebot:pageaudit.PotentialIndexDecision{Status:pageaudit.PotentialNoindex,Reasons:[]string{"noindex_http"}},Yandex:pageaudit.PotentialIndexDecision{Status:pageaudit.PotentialIndexable}}}
 v:=makeConflictDetail(row);html:=render(v)
 if v.HighestClass!="flag-danger"||v.Findings[0].Severity!="Критический"{t.Fatal(v)}
 for _,want:=range []string{"URL из sitemap содержит noindex","Конфликт follow / nofollow","Googlebot","Yandex","Noindex в HTTP","Потенциально индексируемая","Диагностика неполная","приоритет технической проверки"}{if !strings.Contains(html,want){t.Fatalf("missing %q: %s",want,html)}}
 if !strings.Contains(render(conflictDetailView{Known:true,Incomplete:true}),"но диагностика неполная"){t.Fatal("incomplete fallback")}
 if !strings.Contains(render(conflictDetailView{}),"Диагностика конфликтов недоступна"){t.Fatal("unavailable fallback")}
}
