package web

import (
 "database/sql"
 "encoding/json"
 "errors"
 "net/http"
 "net/url"
 "strconv"
 "strings"
 "time"
 "example.com/site-observatory/internal/storage"
)
func(s *Server) pageAudits(w http.ResponseWriter,r *http.Request){
 configs,e:=s.DB.PageAuditConfigs()
 if e!=nil{http.Error(w,"database error",500);return}
 s.render(w,r,"pages.html",view{Title:"Проверка страниц sitemap",PageAuditConfigs:configs})
}
func(s *Server) pageAuditConfigure(w http.ResponseWriter,r *http.Request){
 id,e:=strconv.ParseInt(r.PathValue("id"),10,64)
 if e!=nil{http.NotFound(w,r);return}
 e=s.DB.ConfigurePageAudit(id,r.PostForm.Get("enabled")=="on")
 if errors.Is(e,sql.ErrNoRows){http.NotFound(w,r);return}
 if e!=nil{http.Error(w,"database error",500);return}
 http.Redirect(w,r,"/pages",http.StatusSeeOther)
}
func(s *Server) pageAuditDetail(w http.ResponseWriter,r *http.Request){
 id,e:=strconv.ParseInt(r.PathValue("id"),10,64)
 if e!=nil{http.NotFound(w,r);return}
 monitor,e:=s.DB.Monitor(id)
 if errors.Is(e,sql.ErrNoRows){http.NotFound(w,r);return}
 if e!=nil{http.Error(w,"database error",500);return}
 filter:=r.URL.Query().Get("filter")
 if filter==""{filter="all"}
 if !storage.PageAuditFilterValid(filter){http.Error(w,"Некорректный фильтр",http.StatusBadRequest);return}
 search:=strings.TrimSpace(r.URL.Query().Get("q"))
 if len(search)>200{http.Error(w,"Поиск слишком длинный",http.StatusBadRequest);return}
 number,_:=strconv.Atoi(r.URL.Query().Get("page"))
 if number<1{number=1}
 if number>100000{http.Error(w,"Некорректная страница",http.StatusBadRequest);return}
 advanced:=pageDiagnosticFilter{Bot:r.URL.Query().Get("bot"),Status:r.URL.Query().Get("indexability"),Severity:r.URL.Query().Get("severity")}
 if !advanced.valid(){http.Error(w,"Некорректный диагностический фильтр",400);return}
 now:=time.Now().UTC()
 observations,indexErr:=s.DB.PageConflictObservations(r.Context(),id,now)
 base:=storage.PageAuditFilter{MonitorID:id,Search:search,Status:filter,Page:number,PageSize:25}
 var page storage.PageAuditPage
 if advanced.active(){
  if indexErr!=nil{http.Error(w,"Диагностика временно недоступна",503);return}
  page,e=s.DB.PageAuditFilteredURLs(base,advanced.matches(observations))
 }else{page,e=s.DB.PageAuditFiltered(base)}
 if e!=nil{http.Error(w,"database error",500);return}
 configs,e:=s.DB.PageAuditConfigs()
 if e!=nil{http.Error(w,"database error",500);return}
 var config storage.PageAuditConfig
 for _,v:=range configs{if v.MonitorID==id{config=v;break}}
 issues,e:=s.DB.PageAuditIssueCounts(id)
 if e!=nil{http.Error(w,"database error",500);return}
 events,e:=s.DB.PageAuditEvents(id)
 if e!=nil{http.Error(w,"database error",500);return}
 alertPending,alertActive,e:=s.DB.PageAuditAlertSummary(id)
 if e!=nil{http.Error(w,"database error",500);return}
 progress,e:=s.DB.PageAuditManualProgress(id)
 if e!=nil{http.Error(w,"database error",500);return}
 sitemap,e:=s.DB.SitemapForMonitor(id)
 if e!=nil{http.Error(w,"database error",500);return}
 v:=view{PageManual:progress,PageManualAllowed:monitor.Enabled&&config.Enabled&&sitemap.Enabled&&config.Total>0,PageManualDone:progress.Completed+progress.Skipped,Title:"Аудит страниц",Monitor:monitor,PageAuditPage:page,PageAuditConfig:config,PageAuditIssues:issues,PageFilter:filter,PageSearch:search,PageAuditEvents:events,PageAlertPending:alertPending,PageAlertActive:alertActive}
 v.PageExtendedKnown,v.PageExtendedMissing,v.PageExtendedUnknownChecked,v.PageUnchecked=pageCoverage(config.Total,config.Checked,issues.ExtendedKnown)
 v.PageDiagnosticFilter=advanced
 if indexErr==nil{
  v.PageIndexability=makePageIndexabilityView(storage.SummarizePotentialIndexability(observations),now)
  v.PageCanonicalDetails=makeCanonicalDetails(observations, page.Results)
  v.PageRobotsRedirectDetails=make(map[string]robotsRedirectDetail,len(page.Results))
  v.PageConflictDetails=make(map[string]conflictDetailView,len(page.Results))
  for _,result:=range page.Results{if row,ok:=observations[result.URL];ok{v.PageRobotsRedirectDetails[result.URL]=makeRobotsRedirectDetail(row);v.PageConflictDetails[result.URL]=makeConflictDetail(row)}}
 }
 v.PageBefore=page.Page-1
 v.PageAfter=page.Page+1
 v.PagePreviousURL=pageFilterURL(id,filter,search,v.PageBefore,advanced)
 v.PageNextURL=pageFilterURL(id,filter,search,v.PageAfter,advanced)
 v.PageRefreshURL=pageFilterURL(id,filter,search,page.Page,advanced)
 s.render(w,r,"pages-detail.html",v)
}
func(s *Server) pageAuditRecrawl(w http.ResponseWriter,r *http.Request){
 id,e:=strconv.ParseInt(r.PathValue("id"),10,64)
 if e!=nil||id<=0{http.NotFound(w,r);return}
 scope:=r.PostForm.Get("scope")
 target:=r.PostForm.Get("url")
 if (scope!="site"&&scope!="url")||(scope=="url"&&target=="")||(scope=="site"&&target!=""){http.Error(w,"Некорректный запрос",400);return}
 _,e=s.DB.QueuePageAudit(r.Context(),id,target)
 if errors.Is(e,sql.ErrNoRows){http.NotFound(w,r);return}
 if errors.Is(e,storage.ErrPageAuditUnavailable){http.Error(w,"Включите мониторинг страниц и sitemap",409);return}
 if e!=nil{http.Error(w,"database error",500);return}
 q:=url.Values{}
 if f:=r.PostForm.Get("filter");storage.PageAuditFilterValid(f){q.Set("filter",f)}
 if x:=r.PostForm.Get("q");len(x)<=200&&x!=""{q.Set("q",x)}
 if p,e:=strconv.Atoi(r.PostForm.Get("page"));e==nil&&p>0&&p<=100000{q.Set("page",strconv.Itoa(p))}
 advanced:=pageDiagnosticFilter{Bot:r.PostForm.Get("bot"),Status:r.PostForm.Get("indexability"),Severity:r.PostForm.Get("severity")}
 if advanced.valid(){advanced.addQuery(q)}
 dest:="/pages/"+strconv.FormatInt(id,10)
 if len(q)>0{dest+="?"+q.Encode()}
 http.Redirect(w,r,dest,http.StatusSeeOther)
}

// Clamp independently read counters to maintain coherent UI during concurrent scans.
func pageCoverage(total,checked,known int)(int,int,int,int){
 total=max(0,total)
 checked=max(0,min(total,checked))
 known=max(0,min(checked,known))
 return known,total-known,checked-known,total-checked
}

type pageProgressResponse struct {
 Total int
 Checked int
 Known int
 Missing int
 UnknownChecked int
 Unchecked int
 Manual storage.PageAuditManualProgress
 ManualAllowed bool
}

func(s *Server) pageAuditProgress(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 id,e:=strconv.ParseInt(r.PathValue("id"),10,64)
 if e!=nil||id<=0{http.NotFound(w,r);return}
 monitor,e:=s.DB.Monitor(id)
 if errors.Is(e,sql.ErrNoRows){http.NotFound(w,r);return}
 if e!=nil{http.Error(w,"database error",500);return}
 total,checked,extended,enabled,e:=s.DB.PageAuditCoverage(id)
 if errors.Is(e,sql.ErrNoRows){http.NotFound(w,r);return}
 if e!=nil{http.Error(w,"database error",500);return}
 manual,e:=s.DB.PageAuditManualProgress(id)
 if e!=nil{http.Error(w,"database error",500);return}
 sitemap,e:=s.DB.SitemapForMonitor(id)
 if e!=nil{http.Error(w,"database error",500);return}
 known,missing,unknown,unchecked:=pageCoverage(total,checked,extended)
 w.Header().Set("Content-Type","application/json")
 _=json.NewEncoder(w).Encode(pageProgressResponse{total,checked,known,missing,unknown,unchecked,manual,monitor.Enabled&&enabled&&sitemap.Enabled&&total>0})
}
