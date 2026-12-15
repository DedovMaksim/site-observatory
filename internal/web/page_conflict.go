package web

import (
 "sort"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/storage"
)

type conflictFindingView struct{
 Label,Scope,Severity,Class,RelatedURL string
}
type potentialDecisionView struct{
 Name,Status,Class string
 Reasons []string
 Incomplete bool
}
type conflictDetailView struct{
 Known,Incomplete bool
 HighestClass string
 Findings []conflictFindingView
 Bots []potentialDecisionView
}

var conflictLabels=map[string]string{
 "canonical_target_noindex":"Цель Canonical содержит noindex",
 "canonical_target_redirect_loop":"Цель Canonical ведёт в цикл перенаправлений",
 "sitemap_noindex":"URL из sitemap содержит noindex",
 "sitemap_redirect_loop":"URL из sitemap ведёт в цикл перенаправлений",
 "sitemap_http_error":"URL из sitemap возвращает HTTP-ошибку",
 "canonical_conflicting_targets":"Конфликт целевых URL Canonical",
 "robots_index_conflict":"Конфликт index / noindex",
 "robots_follow_conflict":"Конфликт follow / nofollow",
 "canonical_source_noindex":"Неканонический URL содержит noindex",
 "crawl_block_hides_noindex":"Запрет обхода мешает обнаружить noindex",
 "crawl_block_with_explicit_index":"Запрет обхода при явной директиве index",
 "canonical_target_crawl_blocked":"Обход цели Canonical запрещён",
 "canonical_target_redirect":"Цель Canonical перенаправляет",
 "canonical_target_redirect_limit":"Цель Canonical превышает предел перенаправлений",
 "sitemap_crawl_blocked":"Обход URL из sitemap запрещён",
 "sitemap_noncanonical":"URL из sitemap указывает на другой Canonical",
 "sitemap_redirect":"URL из sitemap перенаправляет",
 "sitemap_redirect_limit":"URL из sitemap превышает предел перенаправлений",
}
var potentialReasons=map[string]string{
 "fetch_failed":"Ошибка запроса",
 "redirect_malformed_location":"Некорректный Location",
 "redirect_loop":"Цикл перенаправлений",
 "redirect_limit":"Достигнут предел перенаправлений",
 "redirect_observed":"Обнаружено перенаправление",
 "http_error":"HTTP-ошибка",
 "crawl_blocked":"Обход запрещён robots.txt",
 "noindex":"Обнаружен noindex",
 "noindex_html":"Noindex в HTML",
 "noindex_http":"Noindex в HTTP",
 "robots_index_conflict":"Конфликт index / noindex",
 "canonical_conflict":"Конфликт Canonical",
 "canonical_invalid":"Некорректный Canonical",
 "canonical_missing":"Canonical не указан",
 "canonical_other":"Canonical указывает на другой URL",
 "response_without_full_content":"Ответ без полного содержимого",
 "direct_response_unknown":"Нет подтверждённого прямого ответа",
 "source_url_invalid":"Некорректный исходный URL",
 "response_url_invalid":"Некорректный URL ответа",
 "redirect_unknown":"Нет данных о перенаправлениях",
 "crawl_unknown":"Обход не подтверждён",
 "robots_unknown":"Директивы Robots не подтверждены",
 "canonical_unknown":"Canonical не подтверждён",
}
func severityPresentation(v pageaudit.ConflictSeverity)(string,string,int){
 switch v{
 case pageaudit.SeverityCritical:return "Критический","flag-danger",0
 case pageaudit.SeverityWarning:return "Предупреждение","flag-warning",1
 case pageaudit.SeverityInfo:return "Информация","flag-recommendation",3
 default:return "Неизвестный уровень","muted",2
 }
}
func scopePresentation(v pageaudit.ConflictScope)string{
 switch v{case pageaudit.ScopePage:return "Страница";case pageaudit.ScopeAll:return "Общие директивы";case pageaudit.ScopeGooglebot:return "Googlebot";case pageaudit.ScopeYandex:return "Yandex";default:return string(v)}
}
func potentialPresentation(v pageaudit.PotentialIndexStatus)(string,string){
 switch v{
 case pageaudit.PotentialIndexable:return "Потенциально индексируемая","up"
 case pageaudit.PotentialNoindex:return "Noindex","flag-warning"
 case pageaudit.PotentialCrawlBlocked:return "Обход запрещён","flag-warning"
 case pageaudit.PotentialNoncanonical:return "Другой Canonical","flag-warning"
 case pageaudit.PotentialRedirect:return "Перенаправление","flag-warning"
 case pageaudit.PotentialUnavailable:return "Недоступна","down"
 default:return "Неизвестно","muted"
 }
}
func makeConflictDetail(row storage.PageConflictObservation)conflictDetailView{
 out:=conflictDetailView{Known:true,Incomplete:row.Analysis.Incomplete}
 _,out.HighestClass,_=severityPresentation(row.Analysis.Severity.Highest)
 findings:=append([]pageaudit.Conflict(nil),row.Analysis.Findings...)
 sort.SliceStable(findings,func(i,j int)bool{
  _,_,a:=severityPresentation(findings[i].Severity())
  _,_,b:=severityPresentation(findings[j].Severity())
  return a<b
 })
 for _,f:=range findings{
  label,ok:=conflictLabels[f.Code];if !ok{label=f.Code}
  severity,class,_:=severityPresentation(f.Severity())
  out.Findings=append(out.Findings,conflictFindingView{Label:label,Scope:scopePresentation(f.Scope),Severity:severity,Class:class,RelatedURL:f.RelatedURL})
 }
 for _,v:=range []struct{name string;decision pageaudit.PotentialIndexDecision}{{"Googlebot",row.Potential.Googlebot},{"Yandex",row.Potential.Yandex}}{
  label,class:=potentialPresentation(v.decision.Status)
  d:=potentialDecisionView{Name:v.name,Status:label,Class:class,Incomplete:v.decision.Incomplete}
  for _,code:=range v.decision.Reasons{reason,ok:=potentialReasons[code];if !ok{reason=code};d.Reasons=append(d.Reasons,reason)}
  out.Bots=append(out.Bots,d)
 }
 return out
}
