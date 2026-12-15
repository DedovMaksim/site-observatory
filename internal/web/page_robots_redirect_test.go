package web

import (
 "bytes"
 "html/template"
 "strings"
 "testing"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/robots"
 "example.com/site-observatory/internal/sitemap"
 "example.com/site-observatory/internal/storage"
)
func TestRobotsRedirectDetailRendering(t *testing.T){
 tpl,e:=template.New("base").ParseFS(assets,"templates/seo-robots-redirect-detail.html");if e!=nil{t.Fatal(e)}
 render:=func(v robotsRedirectDetail)string{t.Helper();var b bytes.Buffer;if e:=tpl.ExecuteTemplate(&b,"seo-robots-redirect-detail.html",v);e!=nil{t.Fatal(e)};return b.String()}
 a:="https://example.com/a"
 row:=storage.PageConflictObservation{Input:pageaudit.ConflictInput{URL:a,ResponseURL:a,ResponseKnown:true,Robots:&pageaudit.RobotsDiagnosis{HTMLKnown:true,HeaderKnown:true,Googlebot:pageaudit.RobotsScopeDiagnosis{HTTP:pageaudit.RobotsRules{Noindex:true},IndexStatus:"blocked",IndexConflict:true}}},
 CrawlAccess:storage.RobotsAccess{Googlebot:robots.Decision{Status:"blocked",Matched:true,Rule:robots.Rule{Pattern:"/a"}},Yandex:robots.Decision{Status:"allowed"}},
 Redirects:storage.NewPageRedirectSnapshot(sitemap.PageTrace{Loop:true,LoopURL:a,Hops:[]sitemap.RedirectHop{{From:a,To:a,Status:301}}},sitemap.ErrRedirectLoop)}
 html:=render(makeRobotsRedirectDetail(row))
 for _,want:=range []string{"Googlebot","Yandex","noindex","Конфликт index / noindex","Disallow: /a","Обнаружен цикл","301","Проверка не завершена успешно","Разрешённый переход не обязательно завершился получением ответа","robots.txt управляет обходом"}{if !strings.Contains(html,want){t.Fatalf("missing %q: %s",want,html)}}
 html=render(robotsRedirectDetail{})
 if !strings.Contains(html,"История переходов недоступна")||!strings.Contains(html,"Расширенные директивы Robots недоступны"){t.Fatal(html)}
}
