package web

import (
 "net/url"
 "strconv"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/storage"
)

type pageDiagnosticFilter struct{Bot,Status,Severity string}
func(f pageDiagnosticFilter)valid()bool{
 switch f.Bot{case "","all","googlebot","yandex":default:return false}
 switch f.Status{case "","indexable","noindex","crawl_blocked","noncanonical","redirect","unavailable","unknown","incomplete":default:return false}
 switch f.Severity{case "","any","critical","warning","info","unknown":default:return false}
 return true
}
func(f pageDiagnosticFilter)active()bool{return f.Status!=""||f.Severity!=""}
func(f pageDiagnosticFilter)addQuery(q url.Values){
 if f.Bot!=""{q.Set("bot",f.Bot)}
 if f.Status!=""{q.Set("indexability",f.Status)}
 if f.Severity!=""{q.Set("severity",f.Severity)}
}
func pageFilterURL(id int64,filter,search string,page int,f pageDiagnosticFilter)string{
 q:=url.Values{"filter":{filter},"q":{search},"page":{strconv.Itoa(max(1,page))}}
 f.addQuery(q)
 return "/pages/"+strconv.FormatInt(id,10)+"?"+q.Encode()
}
func(f pageDiagnosticFilter)matches(rows map[string]storage.PageConflictObservation)map[string]bool{
 out:=map[string]bool{}
 for raw,row:=range rows{
  // Existing table is checked pages only; keep this contract for all filters.
  if row.CheckedAt==""{continue}
  if f.Status!=""{
   decisions:=[]pageaudit.PotentialIndexDecision{row.Potential.Googlebot,row.Potential.Yandex}
   switch f.Bot{case "googlebot":decisions=decisions[:1];case "yandex":decisions=decisions[1:];case "all":decisions=[]pageaudit.PotentialIndexDecision{row.Potential.All}}
   match:=false
   for _,d:=range decisions{if f.Status=="incomplete"&&d.Incomplete||f.Status==string(d.Status){match=true}}
   if !match{continue}
  }
  if f.Severity!=""{
   match:=false
   for _,v:=range row.Analysis.Findings{
    if f.Bot!=""&&string(v.Scope)!=f.Bot&&v.Scope!=pageaudit.ScopePage&&v.Scope!=pageaudit.ScopeAll{continue}
    if f.Severity=="any"||f.Severity==string(v.Severity()){match=true;break}
   }
   if !match{continue}
  }
  out[raw]=true
 }
 return out
}
