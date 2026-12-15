package web

import (
 "fmt"
 "strings"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/robots"
 "example.com/site-observatory/internal/storage"
)

type robotDetail struct {
 Name,HTML,HTTP,Outside,Index,Follow,Crawl,Rule string
 Notes []string
}
type robotsRedirectDetail struct{
 RobotsKnown,ResponseDiffers bool
 ResponseURL,RobotsCheckedAt,RobotsReason string
 Bots []robotDetail
 Redirects *storage.PageRedirectSnapshot
}
func robotsRuleText(r pageaudit.RobotsRules)string{
 var parts []string
 if r.Index{parts=append(parts,"index")}
 if r.Noindex{parts=append(parts,"noindex")}
 if r.Follow{parts=append(parts,"follow")}
 if r.Nofollow{parts=append(parts,"nofollow")}
 if len(parts)==0{return "Не обнаружены"}
 return strings.Join(parts,", ")
}
func directiveLabel(s string)string{
 switch s{case "allowed":return "Разрешено";case "blocked":return "Запрещено";case "unspecified":return "Не задано";default:return "Неизвестно"}
}
func crawlReasonLabel(s string)string{
 switch s{
 case "":return ""
 case "missing_snapshot":return "Нет сохранённого robots.txt"
 case "disabled":return "Мониторинг robots.txt выключен"
 case "unavailable":return "robots.txt недоступен"
 case "missing_provenance":return "Не подтверждён источник robots.txt"
 case "origin_changed","origin_mismatch":return "robots.txt относится к другому источнику"
 case "stale_snapshot":return "Сохранённые данные robots.txt устарели"
 default:return "Доступность обхода не подтверждена"
 }
}
func makeRobotsRedirectDetail(row storage.PageConflictObservation)robotsRedirectDetail{
 in:=row.Input
 a:=row.CrawlAccess
 d:=robotsRedirectDetail{RobotsKnown:in.Robots!=nil,ResponseURL:in.ResponseURL,RobotsCheckedAt:a.CheckedAt,RobotsReason:crawlReasonLabel(a.Reason),Redirects:row.Redirects}
 src,se:=pageaudit.NormalizePageURL(in.URL)
 dst,de:=pageaudit.NormalizePageURL(in.ResponseURL)
 d.ResponseDiffers=!in.ResponseKnown||in.Redirected||se!=nil||de!=nil||src.URL!=dst.URL
 var all,g,y *pageaudit.RobotsScopeDiagnosis
 if in.Robots!=nil{all=&in.Robots.All;g=&in.Robots.Googlebot;y=&in.Robots.Yandex}
 for _,v:=range []struct{name string;scope *pageaudit.RobotsScopeDiagnosis;crawl robots.Decision}{
  {"Общие директивы",all,a.All},{"Googlebot",g,a.Googlebot},{"Yandex",y,a.Yandex},
 }{
  b:=robotDetail{Name:v.name,Index:"Неизвестно",Follow:"Неизвестно",Crawl:"Неизвестно"}
  if x:=v.scope;x!=nil{
   b.HTML=robotsRuleText(x.HTML);b.HTTP=robotsRuleText(x.HTTP);b.Outside=robotsRuleText(x.OutsideHead)
   if !in.Robots.HTMLKnown{b.HTML="Нет подтверждённых HTML-данных"}
   if !in.Robots.HeaderKnown{b.HTTP="Нет подтверждённых HTTP-данных"}
   b.Index=directiveLabel(x.IndexStatus);b.Follow=directiveLabel(x.FollowStatus)
   if x.IndexConflict{b.Notes=append(b.Notes,"Конфликт index / noindex")}
   if x.FollowConflict{b.Notes=append(b.Notes,"Конфликт follow / nofollow")}
   if x.HTMLHTTPIndexConflict||x.HTMLHTTPFollowConflict{b.Notes=append(b.Notes,"Конфликт HTML и HTTP")}
   if x.Incomplete{b.Notes=append(b.Notes,"Диагностика директив неполная")}
  }
  if !v.crawl.Incomplete{b.Crawl=directiveLabel(v.crawl.Status)}
  if v.crawl.Matched{
   kind:="Disallow";if v.crawl.Rule.Allow{kind="Allow"}
   b.Rule=fmt.Sprintf("%s: %s",kind,v.crawl.Rule.Pattern)
  }
  d.Bots=append(d.Bots,b)
 }
 return d
}
