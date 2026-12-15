package web

import (
 "bytes"
 "html/template"
 "fmt"
 "strings"
 "testing"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/storage"
)

func TestCanonicalDetailRendering(t *testing.T){
 tpl,e:=template.New("base").ParseFS(assets,"templates/seo-canonical-detail.html");if e!=nil{t.Fatal(e)}
 render:=func(v canonicalDetailView)string{
  t.Helper();var b bytes.Buffer
  if e:=tpl.ExecuteTemplate(&b,"seo-canonical-detail.html",v);e!=nil{t.Fatal(e)}
  return b.String()
 }
 a,b:="https://example.com/a","https://example.com/b"
 row:=storage.PageConflictObservation{CheckedAt:"2026-12-15T07:00:00Z",Input:pageaudit.ConflictInput{
  URL:a,ResponseURL:a,ResponseKnown:true,
  Canonical:&pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalOther,Target:b,HTMLCount:2,HeaderCount:1,Multiple:true,Relative:1},
  Target:&pageaudit.ConflictTarget{URL:b,HTTPKnown:true,HTTPStatus:404,Crawl:pageaudit.CrawlSignals{Googlebot:pageaudit.CrawlSignal{Status:"blocked"}}},
 }}
 html:=render(makeCanonicalDetail(row))
 for _,want:=range []string{"Указывает на другой URL","Целевой URL: "+b,"HTML: 2","HTTP Link: 1","Несколько деклараций","Относительные URL: 1","HTTP-статус ответа: 404","Обход цели (Googlebot): запрещён"}{
  if !strings.Contains(html,want){t.Fatalf("missing %q: %s",want,html)}
 }
 row.Input.Redirected=true
 html=render(makeCanonicalDetail(row))
 if !strings.Contains(html,"после перенаправления")||strings.Contains(html,"Сохранённые данные о цели"){t.Fatal(html)}
 if !strings.Contains(render(canonicalDetailView{}),"диагностика Canonical недоступна"){t.Fatal("missing legacy fallback")}
}

func TestCanonicalDetailsOnlyVisibleResults(t *testing.T){
 rows:=make(map[string]storage.PageConflictObservation,5000)
 for i:=0;i<5000;i++{
  raw:=fmt.Sprintf("https://example.com/%d",i)
  rows[raw]=storage.PageConflictObservation{Input:pageaudit.ConflictInput{URL:raw,ResponseURL:raw,Canonical:&pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalSelf}}}
 }
 results:=make([]storage.PageAuditResult,0,26)
 for i:=100;i<125;i++{results=append(results,storage.PageAuditResult{URL:fmt.Sprintf("https://example.com/%d",i)})}
 results=append(results,storage.PageAuditResult{URL:"https://example.com/missing"})
 got:=makeCanonicalDetails(rows,results)
 if len(got)!=25{t.Fatalf("expected 25 visible details, got %d",len(got))}
 for _,result:=range results[:25]{if !got[result.URL].Known{t.Fatalf("missing detail for %s",result.URL)}}
 if len(makeCanonicalDetails(rows,nil))!=0{t.Fatal("empty page should not build details")}
}
