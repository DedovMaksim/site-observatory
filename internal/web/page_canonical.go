package web

import (
 "fmt"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/storage"
)

type canonicalDetailView struct{
 Known bool
 CheckedAt string
 Status,Target,ResponseURL string
 ResponseDiffers bool
 HTMLCount,HeaderCount,OutsideHead int
 Notes []string
 TargetDetails []string
}

// Build presentation data only for the current page; the full observations
// remain available for site-wide summaries and canonical target analysis.
func makeCanonicalDetails(rows map[string]storage.PageConflictObservation, results []storage.PageAuditResult)map[string]canonicalDetailView{
 out:=make(map[string]canonicalDetailView,len(results))
 for _,result:=range results{if row,ok:=rows[result.URL];ok{out[result.URL]=makeCanonicalDetail(row)}}
 return out
}

func makeCanonicalDetail(row storage.PageConflictObservation)canonicalDetailView{
 in:=row.Input
 d:=canonicalDetailView{CheckedAt:row.CheckedAt}
 if in.Canonical==nil{return d}
 a:=in.Canonical
 d.Known=true
 d.Target=a.Target
 d.ResponseURL=in.ResponseURL
 d.HTMLCount,d.HeaderCount,d.OutsideHead=a.HTMLCount,a.HeaderCount,a.OutsideHead
 source,se:=pageaudit.NormalizePageURL(in.URL)
 response,re:=pageaudit.NormalizePageURL(in.ResponseURL)
 d.ResponseDiffers=in.Redirected||se!=nil||re!=nil||source.URL!=response.URL
 switch a.Status{
 case pageaudit.CanonicalSelf:d.Status="Указывает на текущий ответ"
 case pageaudit.CanonicalOther:d.Status="Указывает на другой URL"
 case pageaudit.CanonicalMissing:d.Status="Не указан"
 case pageaudit.CanonicalInvalid:d.Status="Некорректная декларация"
 case pageaudit.CanonicalConflict:d.Status="Конфликт целевых URL"
 default:d.Status="Не удалось определить"
 }
 if a.Incomplete{d.Notes=append(d.Notes,"Диагностика неполная")}
 if a.Multiple{d.Notes=append(d.Notes,"Несколько деклараций Canonical")}
 if a.Duplicate{d.Notes=append(d.Notes,"Повторяющиеся декларации")}
 if a.HTMLHTTPConflict{d.Notes=append(d.Notes,"HTML и HTTP Link указывают на разные URL")}
 for _,v:=range []struct{n int;label string}{
  {a.Empty,"Пустые декларации"},{a.Invalid,"Некорректные декларации"},{a.Relative,"Относительные URL"},
  {a.External,"Другой хост"},{a.HTTPDowngrade,"Переход с HTTPS на HTTP"},{a.Fragment,"URL с фрагментом"},{a.Anchored,"HTTP Link с параметром anchor"},
 }{if v.n>0{d.Notes=append(d.Notes,fmt.Sprintf("%s: %d",v.label,v.n))}}
 if x:=in.Target;x!=nil&&!d.ResponseDiffers{
  if x.HTTPKnown{d.TargetDetails=append(d.TargetDetails,fmt.Sprintf("HTTP-статус ответа: %d",x.HTTPStatus))}else{d.TargetDetails=append(d.TargetDetails,"HTTP-статус цели неизвестен")}
  switch{
  case x.RedirectLoop:d.TargetDetails=append(d.TargetDetails,"Обнаружен цикл перенаправлений")
  case x.RedirectLimit:d.TargetDetails=append(d.TargetDetails,"Достигнут предел перенаправлений")
  case x.RedirectKnown&&x.Redirect:d.TargetDetails=append(d.TargetDetails,"Цель перенаправляет")
  case x.RedirectKnown:d.TargetDetails=append(d.TargetDetails,"Перенаправления не обнаружены")
  default:d.TargetDetails=append(d.TargetDetails,"Данные о перенаправлениях недоступны")
  }
  if x.Robots!=nil{
   if x.Robots.Googlebot.Combined.Noindex{d.TargetDetails=append(d.TargetDetails,"Noindex для Googlebot")}
   if x.Robots.Yandex.Combined.Noindex{d.TargetDetails=append(d.TargetDetails,"Noindex для Yandex")}
  }
  for _,v:=range []struct{name string;signal pageaudit.CrawlSignal}{{"Googlebot",x.Crawl.Googlebot},{"Yandex",x.Crawl.Yandex}}{
   status:="неизвестно"
   if !v.signal.Incomplete{switch v.signal.Status{case "allowed":status="разрешён";case "blocked":status="запрещён"}}
   d.TargetDetails=append(d.TargetDetails,"Обход цели ("+v.name+"): "+status)
  }
 }
 return d
}
