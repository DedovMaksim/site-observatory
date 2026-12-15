package web

import (
 "bytes"
 "html/template"
 "strings"
 "testing"
 "time"

 "example.com/site-observatory/internal/storage"
)

func TestIndexabilitySummaryRendering(t *testing.T){
 tpl,e:=template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets,"templates/seo-indexability.html")
 if e!=nil{t.Fatal(e)}
 render:=func(v *pageIndexabilityView)string{
  t.Helper();var b bytes.Buffer
  if e:=tpl.ExecuteTemplate(&b,"seo-indexability.html",v);e!=nil{t.Fatal(e)}
  return b.String()
 }
 now:=time.Date(2026,12,15,7,0,0,0,time.UTC)
 v:=makePageIndexabilityView(storage.PotentialIndexSummary{Total:10,Checked:8,Unchecked:2,
  Googlebot:storage.PotentialIndexCounts{Indexable:6,Noindex:2,Unknown:2,Incomplete:2},
  Yandex:storage.PotentialIndexCounts{Indexable:4,CrawlBlocked:4,Unknown:2,Incomplete:2}},now)
 html:=render(v)
 for _,want:=range []string{"Googlebot","Yandex","60.0%","40.0%","6 из 10","4 из 10","2026-12-15 07:00:00 UTC","Ещё не проверено: 2","Неполная диагностика","не количество страниц в поисковом индексе","Таблица ниже содержит только проверенные URL"}{
  if !strings.Contains(html,want){t.Fatalf("missing %q: %s",want,html)}
 }
 if !strings.Contains(render(makePageIndexabilityView(storage.PotentialIndexSummary{},now)),"нет URL для оценки"){t.Fatal("empty sitemap")}
 if !strings.Contains(render(nil),"Сводка временно недоступна"){t.Fatal("unavailable summary")}
}
