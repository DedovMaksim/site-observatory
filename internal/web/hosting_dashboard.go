package web

import (
 "net/http"
 "database/sql"
 "errors"
 "os"
 "time"
 "strings"
 "fmt"
 "strconv"
 "sort"

 "example.com/site-observatory/internal/storage"
)

func hostingProviderName(provider string) string {
	switch provider {
	case "beget":
		return "Beget"
	case "spaceweb":
		return "SpaceWeb"
	case "reg.ru":
		return "REG.RU"
	case "timeweb":
		return "Timeweb"
	case "firstvds":
		return "FirstVDS"
	case "machost":
		return "MacHost"
	case "hostland":
		return "Hostland"
	default:
		return provider
	}
}

type hostingProfileSite struct {
 ID int64
 Name, URL string
}

type hostingProfileService struct {
 storage.HostingService
 KindLabel string
 Sites []hostingProfileSite
 AvailableSites []hostingProfileSite
 FirstVDSLink storage.FirstVDSLink
 FirstVDSOptions []storage.FirstVDSService
 FirstVDSState string
 RegruLink storage.RegruLink
 RegruOptions []storage.RegruService
 RegruSuggested bool
 RegruDays int
 RegruState string
}

func hostingKindName(kind string) string {
 switch kind {
 case "shared": return "Виртуальный хостинг"
 case "vps": return "VPS / VDS"
 case "dedicated": return "Выделенный сервер"
 default: return "Другая услуга"
 }
}

type hostingSummary struct {
 Account storage.HostingAccount
 Services, Sites int
 ManualDate string
 ManualDays int
 Billing storage.HostingBilling
 BlockDate string
 APIState string
 Attention bool
 ProfileServices []hostingProfileService
 FirstVDS storage.FirstVDSBilling
 FirstVDSDeadline string
 FirstVDSDays int
 FirstVDSHasLinks bool
 FirstVDSImportOptions []storage.FirstVDSService
 Timeweb storage.TimewebBilling
 SpaceWeb storage.SpaceWebBilling
 Regru storage.RegruBilling
 RegruDeadline string
 RegruDays int
 RegruHasLinks bool
 RegruImportOptions []storage.RegruService
 SetupHint string
 APIError string
}

func (s *Server) hostingDashboard(w http.ResponseWriter, r *http.Request) {
 accounts, err := s.DB.HostingAccounts()
 if err != nil { http.Error(w, "Не удалось загрузить аккаунты хостингов", 500); return }
 services, err := s.DB.HostingServices()
 if err != nil { http.Error(w, "Не удалось загрузить услуги хостингов", 500); return }
 zone := os.Getenv("APP_TIMEZONE")
 if zone == "" { zone = "Europe/Moscow" }
 loc, err := time.LoadLocation(zone)
 if err != nil { loc = time.UTC }
 now := time.Now().In(loc)
 v := view{Title:"Хостинги", HostingAccounts:accounts, HostingServiceCount:len(services),HostingAPIAvailable:s.Hosting!=nil}
 if r.URL.Query().Get("api_error")=="firstvds"{v.HostingError="Не удалось выполнить операцию FirstVDS API. Проверьте логин, пароль, разрешённый IP и доступность API. Ручные сроки не изменены."}
 if r.URL.Query().Get("api_error")=="timeweb"{v.HostingError="Не удалось выполнить операцию Timeweb API. Проверьте AppKey, токен и логин. Ручные сроки не изменены."}
 if r.URL.Query().Get("api_error")=="regru"{v.HostingError="Не удалось выполнить операцию REG.RU API. Проверьте логин, альтернативный пароль и разрешённый IP. Последние успешные данные сохранены."}
 if r.URL.Query().Get("api_error")=="spaceweb"{v.HostingError="Не удалось выполнить операцию SpaceWeb API. Проверьте реквизиты и доступность API. Ручные сроки не изменены."}
 if r.URL.Query().Get("api_error")=="beget"{v.HostingError="Не удалось выполнить операцию Beget API. Проверьте реквизиты и доступность API."}
 if v.HostingError!=""{v.HostingError+=hostingAPIReasonMessage(r.URL.Query().Get("api_reason"))}
 apiAccount,_:=strconv.ParseInt(r.URL.Query().Get("api_account"),10,64)
 if r.URL.Query().Get("delete_blocked")!="" {v.HostingError="Удаление заблокировано: сначала отвяжите все связанные мониторы."}
 if err = s.DB.QueryRow("SELECT COUNT(DISTINCT monitor_id) FROM monitor_hosting").Scan(&v.HostingSiteCount); err != nil { http.Error(w,"Не удалось загрузить связи хостингов",500); return }
 monitors,err:=s.DB.Monitors()
 if err!=nil{http.Error(w,"Не удалось загрузить список мониторов",500);return}
 for _, a := range accounts {
  row := hostingSummary{Account:a, APIState:"Ручной режим"}
  if a.ID==apiAccount&&a.Provider==r.URL.Query().Get("api_error")&&r.URL.Query().Get("delete_blocked")==""{row.APIError=v.HostingError}
  for _, binding := range services {
   if binding.Account.ID != a.ID { continue }
   row.Services++
   service := binding.Service
   service.Calculate(now)
   profileService := hostingProfileService{HostingService:service, KindLabel:hostingKindName(service.Kind)}
   sites, queryErr := s.DB.Query("SELECT m.id,m.name,m.url FROM monitor_hosting mh JOIN monitors m ON m.id=mh.monitor_id WHERE mh.service_id=? ORDER BY m.name,m.id",service.ID)
   if queryErr != nil { http.Error(w,"Не удалось загрузить сайты услуги",500); return }
   for sites.Next() {
    var site hostingProfileSite
    if queryErr = sites.Scan(&site.ID,&site.Name,&site.URL); queryErr != nil { sites.Close(); http.Error(w,"Не удалось загрузить сайт услуги",500); return }
    profileService.Sites = append(profileService.Sites,site)
   }
   queryErr = sites.Err()
   sites.Close()
   if queryErr != nil { http.Error(w,"Не удалось загрузить сайты услуги",500); return }
   linked:=make(map[int64]bool)
   for _,site:=range profileService.Sites{linked[site.ID]=true}
   for _,m:=range monitors{
    if !linked[m.ID]{profileService.AvailableSites=append(profileService.AvailableSites,hostingProfileSite{ID:m.ID,Name:m.Name,URL:m.URL})}
   }
   row.ProfileServices = append(row.ProfileServices,profileService)
   if service.HasDate && (row.ManualDate == "" || service.ManualExpiry < row.ManualDate) {
    row.ManualDate, row.ManualDays = service.ManualExpiry, service.DaysLeft
   }
  }
  if err = s.DB.QueryRow("SELECT COUNT(DISTINCT m.monitor_id) FROM monitor_hosting m JOIN hosting_services s ON s.id=m.service_id WHERE s.account_id=?",a.ID).Scan(&row.Sites); err != nil { http.Error(w,"Не удалось загрузить связи хостинга",500); return }
  if a.Provider == "firstvds" {
   row.FirstVDS,err=s.DB.FirstVDSBilling(a.ID)
   row.Billing=storage.HostingBilling{Connected:row.FirstVDS.Connected,CheckedAt:row.FirstVDS.CheckedAt,LastError:row.FirstVDS.LastError}
   for _,remote:=range row.FirstVDS.Services{
    if remote.ExpirationDate!=""&&(row.FirstVDSDeadline==""||remote.ExpirationDate<row.FirstVDSDeadline){row.FirstVDSDeadline=remote.ExpirationDate}
   }
   if row.FirstVDSDeadline!=""{deadline:=storage.HostingService{ManualExpiry:row.FirstVDSDeadline};deadline.Calculate(now);row.FirstVDSDays=deadline.DaysLeft}
  } else if a.Provider == "timeweb" {
   row.Timeweb,err=s.DB.TimewebBilling(a.ID)
   row.Billing=row.Timeweb.HostingBilling
   row.BlockDate=row.Timeweb.PlanExpiresDate
  } else if a.Provider == "spaceweb" {
   var sw storage.SpaceWebBilling
   sw, err = s.DB.SpaceWebBilling(a.ID)
   row.Billing, row.BlockDate = sw.HostingBilling, sw.BlockDate
   row.SpaceWeb = sw
  } else if a.Provider == "reg.ru" {
   row.Regru,err=s.DB.RegruBilling(a.ID)
   row.Billing=row.Regru.HostingBilling
   for _,remote:=range row.Regru.Services{
    if remote.ExpirationDate!=""&&(row.RegruDeadline==""||remote.ExpirationDate<row.RegruDeadline){row.RegruDeadline=remote.ExpirationDate}
   }
   if row.RegruDeadline!=""{deadline:=storage.HostingService{ManualExpiry:row.RegruDeadline};deadline.Calculate(now);row.RegruDays=deadline.DaysLeft}
  } else if a.Provider == "beget" {
   row.Billing, err = s.DB.HostingBilling(a.ID)
  } else { err = nil }
  if err != nil && !errors.Is(err,sql.ErrNoRows) { http.Error(w,"Не удалось загрузить финансовые данные",500); return }
  if row.ManualDate != "" && row.ManualDays <= 30 { row.Attention = true }
  if row.Billing.Connected {
   checked, parseErr := time.Parse(time.RFC3339,row.Billing.CheckedAt)
   switch {
   case row.Billing.LastError != "": row.APIState = "Ошибка синхронизации"; row.Attention = true
   case parseErr != nil || checked.After(now) || now.Sub(checked)>36*time.Hour: row.APIState = "Данные устарели"; row.Attention = true
   default:
    row.APIState = "Подключён"
    if a.Provider=="timeweb"&&row.Timeweb.Blocked{row.Attention=true}else if a.Provider=="reg.ru"{if row.RegruDeadline!=""&&row.RegruDays<=30{row.Attention=true}}else if a.Provider=="firstvds"{if row.FirstVDSDeadline!=""&&row.FirstVDSDays<=30{row.Attention=true}}else if (a.Provider!="spaceweb"||row.BlockDate!="")&&row.Billing.Days <= 30 { row.Attention = true }
   }
  }
  if a.Provider=="reg.ru" {
   links,linkErr:=s.DB.RegruLinks(a.ID)
   if linkErr!=nil{http.Error(w,"Не удалось загрузить соответствия REG.RU",500);return}
   applyRegruLinks(&row,links,now)
  }
  if a.Provider=="firstvds"{
   links,linkErr:=s.DB.FirstVDSLinks(a.ID)
   if linkErr!=nil{http.Error(w,"Не удалось загрузить соответствия FirstVDS",500);return}
   applyFirstVDSLinks(&row,links)
  }
  row.SetupHint=hostingSetupHint(row)
  if row.Attention { v.HostingAttentionCount++ }
  v.HostingSummary = append(v.HostingSummary,row)
 }
 v.HostingFilter = readHostingFilter(r,accounts)
 v.HostingSummary = filterHostingSummary(v.HostingSummary,v.HostingFilter)
 sortHostingSummary(v.HostingSummary,v.HostingFilter.Sort)
 s.render(w,r,"hosting-dashboard.html",v)
}

func (s *Server) hostingAccountCreate(w http.ResponseWriter, r *http.Request) {
 provider, err := resolveHostingProvider(r.PostForm.Get("provider"),r.PostForm.Get("provider_custom"))
 name := strings.TrimSpace(r.PostForm.Get("account"))
 login := strings.TrimSpace(r.PostForm.Get("login"))
 if err != nil || name == "" || len(name)>150 || len(login)>150 {
  http.Error(w,"Укажите провайдера и название аккаунта (до 150 символов). Логин необязателен.",http.StatusBadRequest)
  return
 }
 id, err := s.DB.CreateHostingAccount(storage.HostingAccount{Provider:provider,Name:name,Login:login})
 if err != nil {
  http.Error(w,"Не удалось создать аккаунт хостинга",http.StatusInternalServerError)
  return
 }
 http.Redirect(w,r,fmt.Sprintf("/hosting#hosting-account-%d",id),http.StatusSeeOther)
}

func (s *Server) hostingAccountEdit(w http.ResponseWriter, r *http.Request) {
 aid, err := id(r)
 if err != nil || aid <= 0 { http.NotFound(w,r); return }
 provider, err := resolveHostingProvider(r.PostForm.Get("provider"),r.PostForm.Get("provider_custom"))
 name := strings.TrimSpace(r.PostForm.Get("account"))
 login := strings.TrimSpace(r.PostForm.Get("login"))
 if err != nil || name == "" || len(name)>150 || len(login)>150 {
  http.Error(w,"Проверьте провайдера, название и логин аккаунта.",400); return
 }
 err = s.DB.UpdateHostingAccount(storage.HostingAccount{ID:aid,Provider:provider,Name:name,Login:login})
 switch {
 case errors.Is(err,sql.ErrNoRows): http.NotFound(w,r)
 case errors.Is(err,storage.ErrHostingIdentityLocked): http.Error(w,"Сначала отключите API и удалите соответствия услуг, чтобы изменить провайдера или логин. Название можно изменить без отключения.",http.StatusConflict)
 case err != nil: http.Error(w,"Не удалось обновить аккаунт хостинга",500)
 default: http.Redirect(w,r,fmt.Sprintf("/hosting#hosting-account-%d",aid),http.StatusSeeOther)
 }
}

func hostingKnownProvider(p string) bool {
 switch p {case "beget","spaceweb","reg.ru","timeweb","firstvds","machost","hostland": return true}
 return false
}

func (s *Server) hostingAccountDelete(w http.ResponseWriter,r *http.Request) {
 aid,err:=id(r)
 if err!=nil||aid<=0 {http.NotFound(w,r);return}
 if r.PostForm.Get("confirm")!="yes" {http.Error(w,"Подтвердите удаление профиля.",400);return}
 err=s.DB.DeleteHostingAccount(aid)
 switch {
 case errors.Is(err,sql.ErrNoRows):http.NotFound(w,r)
 case errors.Is(err,storage.ErrHostingAccountLinked):http.Redirect(w,r,fmt.Sprintf("/hosting?delete_blocked=%d#hosting-account-%d",aid,aid),303)
 case err!=nil:http.Error(w,"Не удалось удалить профиль хостинга",500)
 default:http.Redirect(w,r,"/hosting",303)
 }
}

func (s *Server) hostingServiceSave(w http.ResponseWriter,r *http.Request) {
 aid,err:=id(r)
 if err!=nil||aid<=0 {http.NotFound(w,r);return}
 if r.PathValue("action")=="delete" {
  s.hostingServiceDelete(w,r,aid)
  return
 }
 service:=storage.HostingService{AccountID:aid,Name:strings.TrimSpace(r.PostForm.Get("service")),Kind:r.PostForm.Get("kind"),ManualExpiry:strings.TrimSpace(r.PostForm.Get("expiry"))}
 if service.Name==""||len(service.Name)>150||!storage.ValidHostingDate(service.ManualExpiry){http.Error(w,"Проверьте название и дату оплаты услуги.",400);return}
 switch service.Kind{case "shared","vps","dedicated","other":default:http.Error(w,"Неизвестный тип услуги.",400);return}
 switch r.PathValue("action") {
 case "create":
  var exists int
  if err=s.DB.QueryRow("SELECT COUNT(*) FROM hosting_accounts WHERE id=?",aid).Scan(&exists);err!=nil{http.Error(w,"Ошибка базы данных",500);return}
  if exists==0{http.NotFound(w,r);return}
  _,err=s.DB.CreateHostingService(service)
 case "edit":
  service.ID,err=strconv.ParseInt(r.PostForm.Get("service_id"),10,64)
  if err!=nil||service.ID<=0{http.Error(w,"Некорректная услуга",400);return}
  err=s.DB.UpdateHostingService(service)
 default:http.NotFound(w,r);return
 }
 if errors.Is(err,sql.ErrNoRows){http.NotFound(w,r);return}
 if err!=nil{http.Error(w,"Не удалось сохранить услугу",500);return}
 http.Redirect(w,r,fmt.Sprintf("/hosting#hosting-account-%d",aid),303)
}

func (s *Server) hostingServiceMonitor(w http.ResponseWriter,r *http.Request) {
 aid,err:=id(r)
 if err!=nil||aid<=0{http.NotFound(w,r);return}
 sid,e1:=strconv.ParseInt(r.PostForm.Get("service_id"),10,64)
 mid,e2:=strconv.ParseInt(r.PostForm.Get("monitor_id"),10,64)
 action:=r.PostForm.Get("action")
 if e1!=nil||e2!=nil||sid<=0||mid<=0||(action!="link"&&action!="unlink"){http.Error(w,"Некорректная привязка",400);return}
 err=s.DB.ChangeHostingServiceMonitor(aid,sid,mid,action=="link")
 if errors.Is(err,sql.ErrNoRows){http.NotFound(w,r);return}
 if err!=nil{http.Error(w,"Не удалось изменить привязку сайта",500);return}
 http.Redirect(w,r,fmt.Sprintf("/hosting#hosting-account-%d",aid),303)
}

func (s *Server) hostingServiceDelete(w http.ResponseWriter,r *http.Request,aid int64) {
 sid,err:=strconv.ParseInt(r.PostForm.Get("service_id"),10,64)
 if err!=nil||sid<=0{http.Error(w,"Некорректная услуга",400);return}
 if r.PostForm.Get("confirm")!="yes"{http.Error(w,"Подтвердите удаление услуги.",400);return}
 err=s.DB.DeleteHostingService(aid,sid)
 switch {
 case errors.Is(err,sql.ErrNoRows):http.NotFound(w,r)
 case errors.Is(err,storage.ErrHostingServiceLinked):http.Redirect(w,r,fmt.Sprintf("/hosting?delete_blocked=%d#hosting-account-%d",aid,aid),303)
 case err!=nil:http.Error(w,"Не удалось удалить услугу",500)
 default:http.Redirect(w,r,fmt.Sprintf("/hosting#hosting-account-%d",aid),303)
 }
}

func (s *Server) hostingBegetAPI(w http.ResponseWriter,r *http.Request){
 aid,err:=id(r)
 if err!=nil||aid<=0{http.NotFound(w,r);return}
 if s.Hosting==nil{http.Error(w,"Интеграция недоступна",503);return}
 account,err:=s.DB.HostingAccountByID(aid)
 if errors.Is(err,sql.ErrNoRows){http.NotFound(w,r);return}
 if err!=nil{http.Error(w,"Не удалось загрузить аккаунт",500);return}
 if account.Provider!="beget"{http.NotFound(w,r);return}
 switch r.PostForm.Get("action"){
 case "connect":
  password:=r.PostForm.Get("api_password")
  if account.Login==""||password==""||len(password)>1024{http.Error(w,"Нужен логин и отдельный API-пароль Beget.",400);return}
  err=s.Hosting.Connect(r.Context(),account,password)
 case "refresh":err=s.Hosting.Refresh(r.Context(),aid)
 case "disconnect":
  if r.PostForm.Get("confirm")!="yes"{http.Error(w,"Подтвердите отключение API.",400);return}
  err=s.Hosting.Disconnect(aid)
 default:http.Error(w,"Неизвестное действие",400);return
 }
 if err!=nil{hostingAPIErrorRedirect(w,r,"beget",aid,err);return}
 http.Redirect(w,r,fmt.Sprintf("/hosting#hosting-account-%d",aid),303)
}

func (s *Server) hostingSpaceWebAPI(w http.ResponseWriter,r *http.Request){
 aid,err:=id(r)
 if err!=nil||aid<=0{http.NotFound(w,r);return}
 if s.Hosting==nil{http.Error(w,"Интеграция недоступна",503);return}
 account,err:=s.DB.HostingAccountByID(aid)
 if errors.Is(err,sql.ErrNoRows){http.NotFound(w,r);return}
 if err!=nil{http.Error(w,"Не удалось загрузить аккаунт",500);return}
 if account.Provider!="spaceweb"{http.NotFound(w,r);return}
 switch r.PostForm.Get("action"){
 case "connect":
  token:=strings.TrimSpace(r.PostForm.Get("api_token"))
  if token==""||len(token)>4096||strings.ContainsAny(token," \r\n\t"){http.Error(w,"Некорректный токен SpaceWeb",400);return}
  err=s.Hosting.ConnectSpaceWeb(r.Context(),account,token)
 case "login":
  login:=strings.TrimSpace(r.PostForm.Get("spaceweb_login"))
  password:=r.PostForm.Get("spaceweb_password")
  if login==""||len(login)>150||password==""||len(password)>1024{http.Error(w,"Укажите логин и пароль SpaceWeb",400);return}
  if account.Login!=""&&login!=account.Login{http.Error(w,"Логин должен совпадать с логином профиля",400);return}
  err=s.Hosting.ConnectSpaceWebLogin(r.Context(),account,login,password)
 case "refresh":err=s.Hosting.RefreshSpaceWeb(r.Context(),aid)
 case "disconnect":
  if r.PostForm.Get("confirm")!="yes"{http.Error(w,"Подтвердите отключение API.",400);return}
  err=s.Hosting.Disconnect(aid)
 default:http.Error(w,"Неизвестное действие",400);return
 }
 if err!=nil{hostingAPIErrorRedirect(w,r,"spaceweb",aid,err);return}
 http.Redirect(w,r,fmt.Sprintf("/hosting#hosting-account-%d",aid),303)
}

func (s *Server) hostingDashboardMatches(w http.ResponseWriter,r *http.Request){
 aid,err:=id(r)
 sid,e:=strconv.ParseInt(r.PostForm.Get("service_id"),10,64)
 if err!=nil||e!=nil||aid<=0||sid<=0{http.Error(w,"Некорректная услуга",400);return}
 if s.Hosting==nil{http.Error(w,"Интеграция недоступна",503);return}
 var account storage.HostingAccount
 var service string
 err=s.DB.QueryRow(`SELECT a.id,a.provider,a.name,a.login,s.name FROM hosting_accounts a JOIN hosting_services s ON s.account_id=a.id JOIN hosting_billing b ON b.account_id=a.id WHERE a.id=? AND s.id=? AND s.kind='shared' AND a.provider IN ('beget','spaceweb')`,aid,sid).Scan(&account.ID,&account.Provider,&account.Name,&account.Login,&service)
 if errors.Is(err,sql.ErrNoRows){http.NotFound(w,r);return}
 if err!=nil{http.Error(w,"Не удалось загрузить услугу",500);return}
 v:=view{Title:"Сопоставление сайтов",HostingMatchAccount:account,HostingMatchService:sid,HostingMatchServiceName:service}
 if account.Provider=="spaceweb"{v.HostingMatches,err=s.Hosting.MatchesSpaceWeb(r.Context(),aid,sid)}else{v.HostingMatches,err=s.Hosting.Matches(r.Context(),aid,sid)}
 if err!=nil{v.HostingError="Не удалось получить список сайтов через API. Проверьте подключение."}else{v.HostingMatchDone=true}
 s.render(w,r,"hosting-dashboard-matches.html",v)
}

type hostingFilter struct {
 Search, Provider, Status, Sort string
 Providers []string
}

func readHostingFilter(r *http.Request,accounts []storage.HostingAccount) hostingFilter {
 q:=r.URL.Query()
 f:=hostingFilter{Search:strings.TrimSpace(q.Get("q")),Status:q.Get("status"),Sort:q.Get("sort")}
 seen:=map[string]bool{}
 for _,a:=range accounts{
  if !seen[a.Provider]{seen[a.Provider]=true;f.Providers=append(f.Providers,a.Provider)}
 }
 if seen[q.Get("provider")]{f.Provider=q.Get("provider")}
 switch f.Status{
 case "attention","critical","api","manual","unknown","error":
 default:f.Status=""
 }
 switch f.Sort{
 case "name","deadline","balance","sites","services":
 default:f.Sort="provider"
 }
 return f
}

func hostingNearestDays(row hostingSummary)(int,bool){
 days,known:=row.ManualDays,row.ManualDate!=""
 if row.Billing.Connected&&row.APIState=="Подключён"{
  apiDays,apiKnown:=row.Billing.Days,row.Account.Provider!="firstvds"
  if row.Account.Provider=="spaceweb"{apiKnown=row.BlockDate!=""}
  if row.Account.Provider=="reg.ru"{apiDays,apiKnown=row.RegruDays,row.RegruDeadline!=""}
  if row.Account.Provider=="firstvds"{apiDays,apiKnown=row.FirstVDSDays,row.FirstVDSDeadline!=""}
  if row.Account.Provider=="timeweb"&&row.Timeweb.Blocked{apiDays=min(apiDays,0)}
  if apiKnown&&(!known||apiDays<days){days,known=apiDays,true}
 }
 return days,known
}

func filterHostingSummary(rows []hostingSummary,f hostingFilter)[]hostingSummary{
 out:=make([]hostingSummary,0,len(rows))
 search:=strings.ToLower(strings.TrimSpace(f.Search))
 for _,row:=range rows{
  if f.Provider!=""&&row.Account.Provider!=f.Provider{continue}
  days,known:=hostingNearestDays(row)
  switch f.Status{
  case "attention":if !row.Attention{continue}
  case "critical":if !known||days>7{continue}
  case "api":if !row.Billing.Connected{continue}
  case "manual":if row.Billing.Connected{continue}
  case "unknown":if known{continue}
  case "error":if !row.Billing.Connected||row.APIState=="Подключён"{continue}
  }
  if search!=""{
   values:=[]string{row.Account.Provider,hostingProviderName(row.Account.Provider),row.Account.Name,row.Account.Login}
   for _,service:=range row.ProfileServices{
    values=append(values,service.Name,service.KindLabel)
    for _,site:=range service.Sites{values=append(values,site.Name,site.URL)}
   }
   found:=false
   for _,value:=range values{if strings.Contains(strings.ToLower(value),search){found=true;break}}
   if !found{continue}
  }
  out=append(out,row)
 }
 return out
}

 // sortHostingSummary sorts the filtered view without affecting stored records.
 // Unknown or stale financial values always follow known values.
func sortHostingSummary(rows []hostingSummary,order string){
 nameLess:=func(a,b hostingSummary)bool{
  an,bn:=strings.ToLower(a.Account.Name),strings.ToLower(b.Account.Name)
  if an!=bn{return an<bn}
  if a.Account.Provider!=b.Account.Provider{return a.Account.Provider<b.Account.Provider}
  return a.Account.ID<b.Account.ID
 }
 sort.SliceStable(rows,func(i,j int)bool{
  a,b:=rows[i],rows[j]
  switch order{
  case "deadline":
   ad,ak:=hostingNearestDays(a);bd,bk:=hostingNearestDays(b)
   if ak!=bk{return ak}
   if ak&&ad!=bd{return ad<bd}
  case "balance":
   ak:=a.Billing.Connected&&a.APIState=="Подключён"&&(a.Account.Provider!="reg.ru"||a.Regru.Currency=="RUR"||a.Regru.Currency=="RUB")
   bk:=b.Billing.Connected&&b.APIState=="Подключён"&&(b.Account.Provider!="reg.ru"||b.Regru.Currency=="RUR"||b.Regru.Currency=="RUB")
   if ak!=bk{return ak}
   if ak&&a.Billing.Balance!=b.Billing.Balance{return a.Billing.Balance<b.Billing.Balance}
  case "sites":
   if a.Sites!=b.Sites{return a.Sites>b.Sites}
  case "services":
   if a.Services!=b.Services{return a.Services>b.Services}
  case "name":
  default:
   if a.Account.Provider!=b.Account.Provider{return a.Account.Provider<b.Account.Provider}
  }
  return nameLess(a,b)
 })
}

func hostingDaysClass(days int)string{
 switch{case days<=7:return "domain-critical";case days<=30:return "domain-warning";default:return "domain-safe"}
}
func hostingDaysLabel(days int)string{
 switch{case days<0:return fmt.Sprintf("Просрочено на %d дн.",-days);case days==0:return "Сегодня";default:return fmt.Sprintf("%d дн.",days)}
}
func hostingAPIClass(state string)string{
 switch state{case "Подключён":return "domain-safe";case "Ошибка синхронизации":return "domain-critical";case "Данные устарели":return "domain-warning";default:return "domain-unknown"}
}
func (row hostingSummary) DeadlineClass()string{
 if days,known:=hostingNearestDays(row);known{return hostingDaysClass(days)}
 return "domain-unknown"
}
func (row hostingSummary) AttentionClass()string{
 if days,known:=hostingNearestDays(row);known&&days<=7{return "domain-critical"}
 if row.APIState=="Ошибка синхронизации"{return "domain-critical"}
 if row.Attention{return "domain-warning"}
 return row.DeadlineClass()
}
func (row hostingSummary) AttentionLabel()string{
 if row.Account.Provider=="timeweb"&&row.Billing.Connected&&row.APIState=="Подключён"&&row.Timeweb.Blocked{return "Аккаунт заблокирован"}
 if days,known:=hostingNearestDays(row);known&&days<0{return "Просрочено"}
 if days,known:=hostingNearestDays(row);known&&days<=7{return "Критический срок"}
 if row.APIState=="Ошибка синхронизации"{return "Ошибка API"}
 if row.APIState=="Данные устарели"{return "Устаревшие данные"}
 if row.Attention{return "Требует внимания"}
 if _,known:=hostingNearestDays(row);known{return "Норма"}
 return "Нет сроков"
}

 // Format display dates only; ISO values remain unchanged in storage and forms.
func hostingDate(value string)string{
 if value==""{return "—"}
 t,err:=time.Parse("2006-01-02",value)
 if err!=nil{return value}
 return t.Format("02.01.2006")
}
func hostingTimestamp(value string)string{
 if value==""{return "—"}
 t,err:=time.Parse(time.RFC3339,value)
 if err!=nil{return value}
 zone:=os.Getenv("APP_TIMEZONE")
 if zone==""{zone="Europe/Moscow"}
 loc,err:=time.LoadLocation(zone)
 if err!=nil{loc=time.UTC}
 return t.In(loc).Format("02.01.2006 15:04 MST")
}

func (s *Server) hostingRegruAPI(w http.ResponseWriter,r *http.Request){
 aid,err:=id(r)
 if err!=nil||aid<=0{http.NotFound(w,r);return}
 if s.Hosting==nil{http.Error(w,"Интеграция недоступна",503);return}
 a,err:=s.DB.HostingAccountByID(aid)
 if errors.Is(err,sql.ErrNoRows){http.NotFound(w,r);return}
 if err!=nil{http.Error(w,"Не удалось загрузить аккаунт",500);return}
 if a.Provider!="reg.ru"{http.NotFound(w,r);return}
 switch r.PostForm.Get("action"){
 case "connect":
  password:=r.PostForm.Get("api_password")
  if a.Login==""||password==""||len(password)>1024{http.Error(w,"Нужен логин и альтернативный API-пароль REG.RU.",400);return}
  err=s.Hosting.ConnectRegru(r.Context(),a,password)
 case "refresh":err=s.Hosting.RefreshRegru(r.Context(),aid)
 case "disconnect":
  if r.PostForm.Get("confirm")!="yes"{http.Error(w,"Подтвердите отключение API.",400);return}
  err=s.Hosting.DisconnectRegru(a)
 default:http.Error(w,"Неизвестное действие",400);return
 }
 if err!=nil{hostingAPIErrorRedirect(w,r,"regru",aid,err);return}
 http.Redirect(w,r,fmt.Sprintf("/hosting#hosting-account-%d",aid),303)
}
func(row hostingSummary) CurrencyLabel()string{
 if row.Account.Provider=="reg.ru"&&row.Regru.Currency!="RUR"&&row.Regru.Currency!="RUB"{return row.Regru.Currency}
 return "₽"
}

func applyRegruLinks(row *hostingSummary,links []storage.RegruLink,now time.Time){
 row.RegruHasLinks=len(links)>0
 row.RegruImportOptions=nil
 byService:=map[int64]storage.RegruLink{}
 used:=map[string]int64{}
 // Use one coherent billing snapshot when rendering deadlines.
 remotes:=map[string]storage.RegruService{}
 for _,remote:=range row.Regru.Services{remotes[remote.RemoteID]=remote}
 for _,link:=range links{
  link.Remote,link.Found=remotes[link.RemoteID]
  byService[link.ServiceID]=link
  used[link.RemoteID]=link.ServiceID
 }
 for i:=range row.ProfileServices{
  svc:=&row.ProfileServices[i]
  svc.RegruLink=byService[svc.ID]
  svc.RegruOptions=nil
  svc.RegruSuggested=false
  svc.RegruState=""
  svc.RegruDays=0
  if svc.Kind!="shared"{continue}
  if svc.RegruLink.RemoteID!=""{
   switch{
   case !row.Billing.Connected:svc.RegruState="API отключён"
   case row.APIState!="Подключён":svc.RegruState="Данные неактуальны"
   case !svc.RegruLink.Found:svc.RegruState="Услуга отсутствует в API";row.Attention=true
   case svc.RegruLink.Remote.ExpirationDate=="":svc.RegruState="Срок неизвестен"
   default:
    deadline:=storage.HostingService{ManualExpiry:svc.RegruLink.Remote.ExpirationDate}
    deadline.Calculate(now)
    svc.RegruDays=deadline.DaysLeft
    svc.RegruState="Актуальный срок"
   }
  }
  if row.Billing.Connected&&row.APIState=="Подключён"{
   for _,remote:=range row.Regru.Services{
    if owner:=used[remote.RemoteID];owner==0||owner==svc.ID{svc.RegruOptions=append(svc.RegruOptions,remote)}
   }
  }
 }
 if row.Billing.Connected&&row.APIState=="Подключён"{
  unmapped:=false
  for _,svc:=range row.ProfileServices{if svc.Kind=="shared"&&svc.RegruLink.RemoteID==""{unmapped=true}}
  if !unmapped{for _,remote:=range row.Regru.Services{if used[remote.RemoteID]==0{row.RegruImportOptions=append(row.RegruImportOptions,remote)}}}
 }
 // Suggest only a unique, unclaimed pair. The existing POST handler
 // still validates ownership and freshness when the administrator confirms.
 if row.Account.Provider=="reg.ru"&&row.Billing.Connected&&row.APIState=="Подключён"&&len(row.ProfileServices)==1&&len(row.Regru.Services)==1&&len(links)==0{
  svc:=&row.ProfileServices[0]
  svc.RegruSuggested=svc.Kind=="shared"&&len(svc.RegruOptions)==1
 }
}
func(s *Server) hostingRegruLink(w http.ResponseWriter,r *http.Request){
 aid,e:=id(r)
 if e==nil&&aid>0&&r.PostForm.Get("action")=="import"{s.hostingRegruImport(w,r,aid);return}
 sid,e2:=strconv.ParseInt(r.PostForm.Get("service_id"),10,64)
 if e!=nil||e2!=nil||aid<=0||sid<=0{http.Error(w,"Некорректная услуга",400);return}
 switch r.PostForm.Get("action"){
 case "link":
  remote:=r.PostForm.Get("remote_id")
  if remote==""||len(remote)>20{http.Error(w,"Выберите услугу REG.RU",400);return}
  e=s.DB.SetRegruLink(aid,sid,remote,time.Now())
 case "unlink":
  e=s.DB.DeleteRegruLink(aid,sid)
 default:http.Error(w,"Неизвестное действие",400);return
 }
 switch{
 case errors.Is(e,sql.ErrNoRows):http.NotFound(w,r)
 case errors.Is(e,storage.ErrRegruAlreadyLinked):http.Error(w,"Услуга REG.RU уже связана с другой локальной услугой.",409)
 case errors.Is(e,storage.ErrRegruSnapshotStale):http.Error(w,"Обновите данные REG.RU перед сопоставлением.",409)
 case e!=nil:http.Error(w,"Не удалось сохранить соответствие REG.RU",500)
 default:http.Redirect(w,r,fmt.Sprintf("/hosting#hosting-account-%d",aid),303)
 }
}

func(s *Server) hostingRegruImport(w http.ResponseWriter,r *http.Request,aid int64){
 remote:=r.PostForm.Get("remote_id")
 if remote==""||len(remote)>20{http.Error(w,"Выберите услугу REG.RU",400);return}
 sid,e:=s.DB.ImportRegruService(aid,remote,time.Now())
 switch{
 case errors.Is(e,sql.ErrNoRows):http.NotFound(w,r)
 case errors.Is(e,storage.ErrRegruAlreadyLinked):http.Error(w,"Услуга уже добавлена.",409)
 case errors.Is(e,storage.ErrRegruUnmappedLocal):http.Error(w,"Сначала сопоставьте существующие услуги REG.RU.",409)
 case errors.Is(e,storage.ErrRegruSnapshotStale):http.Error(w,"Обновите данные REG.RU перед добавлением.",409)
 case e!=nil:http.Error(w,"Не удалось добавить услугу REG.RU",500)
 default:http.Redirect(w,r,fmt.Sprintf("/hosting#hosting-service-%d",sid),303)
 }
}
func hostingSetupHint(row hostingSummary)string{
 api:=row.Account.Provider=="reg.ru"||row.Account.Provider=="beget"||row.Account.Provider=="spaceweb"||row.Account.Provider=="timeweb"||row.Account.Provider=="firstvds"
 switch{
 case api&&!row.Billing.Connected:return "Следующий шаг: подключите API или используйте ручной срок."
 case api&&row.APIState!="Подключён":return "Следующий шаг: проверьте подключение и обновите данные API."
 case len(row.RegruImportOptions)>0||len(row.FirstVDSImportOptions)>0:return "Следующий шаг: добавьте полученные через API услуги."
 case row.Services==0:return "Следующий шаг: добавьте услугу хостинга."
 case row.Account.Provider=="spaceweb"&&row.Billing.Connected&&row.BlockDate==""&&row.ManualDate=="":return "API не сообщает срок блокировки. Укажите ручную дату оплаты услуги."
 }
 if row.Account.Provider=="reg.ru"&&row.Billing.Connected{
  for _,svc:=range row.ProfileServices{if svc.Kind=="shared"&&(svc.RegruLink.RemoteID==""||!svc.RegruLink.Found){return "Следующий шаг: проверьте соответствие услуги REG.RU."}}
 }
 if row.Sites==0{return "Следующий шаг: привяжите монитор сайта к услуге."}
 return ""
}

func(s *Server) hostingTimewebAPI(w http.ResponseWriter,r *http.Request){
 aid,e:=id(r);if e!=nil||aid<=0{http.NotFound(w,r);return}
 a,e:=s.DB.HostingAccountByID(aid)
 if errors.Is(e,sql.ErrNoRows){http.NotFound(w,r);return}
 if e!=nil{http.Error(w,"Не удалось загрузить аккаунт",500);return}
 if a.Provider!="timeweb"{http.NotFound(w,r);return}
 action:=r.PostForm.Get("action")
 if action=="disconnect"{
  if r.PostForm.Get("confirm")!="yes"{http.Error(w,"Подтвердите отключение API",400);return}
  if s.Hosting!=nil{e=s.Hosting.Disconnect(aid)}else{e=s.DB.DisconnectHostingBilling(aid)}
 }else{
  if s.Hosting==nil{http.Error(w,"Интеграция недоступна",503);return}
  key:=strings.TrimSpace(r.PostForm.Get("app_key"))
  switch action{
  case "connect","login":
   if a.Login==""||key==""||len(key)>4096||strings.ContainsAny(key," \r\n\t"){http.Error(w,"Укажите логин профиля и корректный AppKey",400);return}
   if action=="connect"{
    token:=strings.TrimSpace(r.PostForm.Get("api_token"))
    if token==""||len(token)>4096||strings.ContainsAny(token," \r\n\t"){http.Error(w,"Некорректный токен Timeweb",400);return}
    e=s.Hosting.ConnectTimeweb(r.Context(),a,key,token)
   }else{
    password:=r.PostForm.Get("api_password")
    if password==""||len(password)>1024{http.Error(w,"Укажите пароль Timeweb",400);return}
    e=s.Hosting.ConnectTimewebLogin(r.Context(),a,key,password)
   }
  case "refresh":e=s.Hosting.RefreshTimeweb(r.Context(),aid)
  default:http.Error(w,"Неизвестное действие",400);return
  }
 }
 if e!=nil{hostingAPIErrorRedirect(w,r,"timeweb",aid,e);return}
 http.Redirect(w,r,fmt.Sprintf("/hosting#hosting-account-%d",aid),303)
}

func(s *Server) hostingFirstVDSAPI(w http.ResponseWriter,r *http.Request){
 aid,e:=id(r);if e!=nil||aid<=0{http.NotFound(w,r);return}
 a,e:=s.DB.HostingAccountByID(aid)
 if errors.Is(e,sql.ErrNoRows){http.NotFound(w,r);return}
 if e!=nil{http.Error(w,"Не удалось загрузить аккаунт",500);return}
 if a.Provider!="firstvds"{http.NotFound(w,r);return}
 switch r.PostForm.Get("action"){
 case "disconnect":
  if r.PostForm.Get("confirm")!="yes"{http.Error(w,"Подтвердите отключение API",400);return}
  if s.Hosting!=nil{e=s.Hosting.DisconnectFirstVDS(a)}else{e=s.DB.DisconnectVerifiedFirstVDS(a)}
 case "connect":
  if s.Hosting==nil{http.Error(w,"Интеграция недоступна",503);return}
  password:=r.PostForm.Get("api_password")
  if a.Login==""||strings.ContainsAny(a.Login,":\r\n")||password==""||len(password)>1024{http.Error(w,"Укажите корректный логин и пароль FirstVDS",400);return}
  e=s.Hosting.ConnectFirstVDS(r.Context(),a,password)
 case "refresh":
  if s.Hosting==nil{http.Error(w,"Интеграция недоступна",503);return}
  e=s.Hosting.RefreshFirstVDS(r.Context(),aid)
 default:http.Error(w,"Неизвестное действие",400);return
 }
 if e!=nil{hostingAPIErrorRedirect(w,r,"firstvds",aid,e);return}
 http.Redirect(w,r,fmt.Sprintf("/hosting#hosting-account-%d",aid),303)
}

func applyFirstVDSLinks(row *hostingSummary,links []storage.FirstVDSLink){
 row.FirstVDSHasLinks=len(links)>0
 byService:=map[int64]storage.FirstVDSLink{}
 used:=map[string]int64{}
 remoteMap:=map[string]storage.FirstVDSService{}
 for _,remote:=range row.FirstVDS.Services{remoteMap[remote.RemoteID]=remote}
 for _,link:=range links{
  link.Remote,link.Found=remoteMap[link.RemoteID]
  byService[link.ServiceID]=link
  used[link.RemoteID]=link.ServiceID
 }
 fresh:=row.FirstVDS.Connected&&row.APIState=="Подключён"
 unmapped:=false
 for i:=range row.ProfileServices{
  svc:=&row.ProfileServices[i]
  if svc.Kind!="vps"{continue}
  svc.FirstVDSLink=byService[svc.ID]
  if svc.FirstVDSLink.RemoteID==""{unmapped=true}else{
   switch{
   case !row.FirstVDS.Connected:svc.FirstVDSState="API отключён"
   case !fresh:svc.FirstVDSState="Данные неактуальны"
   case !svc.FirstVDSLink.Found:svc.FirstVDSState="Сервер отсутствует в API";row.Attention=true
   case svc.FirstVDSLink.Remote.ExpirationDate=="":svc.FirstVDSState="Срок неизвестен"
   default:svc.FirstVDSState="Актуальный срок"
   }
  }
  if fresh{for _,remote:=range row.FirstVDS.Services{if owner:=used[remote.RemoteID];owner==0||owner==svc.ID{svc.FirstVDSOptions=append(svc.FirstVDSOptions,remote)}}}
 }
 if fresh&&!unmapped{for _,remote:=range row.FirstVDS.Services{if used[remote.RemoteID]==0{row.FirstVDSImportOptions=append(row.FirstVDSImportOptions,remote)}}}
}
func(s *Server) hostingFirstVDSLink(w http.ResponseWriter,r *http.Request){
 aid,e:=id(r);if e!=nil||aid<=0{http.NotFound(w,r);return}
 action:=r.PostForm.Get("action")
 remote:=r.PostForm.Get("remote_id")
 if (action=="link"||action=="import")&&(remote==""||len(remote)>20){http.Error(w,"Выберите сервер FirstVDS",400);return}
 var sid int64
 if action=="import"{
  sid,e=s.DB.ImportFirstVDSService(aid,remote,time.Now())
 }else{
  sid,e=strconv.ParseInt(r.PostForm.Get("service_id"),10,64)
  if e!=nil||sid<=0{http.Error(w,"Некорректная услуга",400);return}
  switch action{
  case "link":e=s.DB.SetFirstVDSLink(aid,sid,remote,time.Now())
  case "unlink":e=s.DB.DeleteFirstVDSLink(aid,sid)
  default:http.Error(w,"Неизвестное действие",400);return
  }
 }
 switch{
 case errors.Is(e,sql.ErrNoRows):http.NotFound(w,r)
 case errors.Is(e,storage.ErrFirstVDSAlreadyLinked):http.Error(w,"Сервер FirstVDS уже связан с локальной услугой.",409)
 case errors.Is(e,storage.ErrFirstVDSUnmappedLocal):http.Error(w,"Сначала сопоставьте существующие услуги VPS / VDS.",409)
 case errors.Is(e,storage.ErrFirstVDSSnapshotStale):http.Error(w,"Обновите данные FirstVDS перед сопоставлением.",409)
 case e!=nil:http.Error(w,"Не удалось сохранить соответствие FirstVDS",500)
 default:http.Redirect(w,r,fmt.Sprintf("/hosting#hosting-service-%d",sid),303)
 }
}

 // Never expose arbitrary provider responses or internal errors in URLs or HTML.
func hostingAPIErrorRedirect(w http.ResponseWriter,r *http.Request,provider string,aid int64,err error){
 reason:=""
 switch err.Error(){
 case "SpaceWeb connection failed","Timeweb connection failed":reason="network"
 case "SpaceWeb authorization rejected","Timeweb authorization rejected","SpaceWeb API rejected request":reason="auth"
 case "invalid SpaceWeb billing response","invalid SpaceWeb billing fields","invalid SpaceWeb bonus balance","invalid Timeweb billing fields","invalid Timeweb plan expiry":reason="billing"
 case "invalid SpaceWeb response","invalid Timeweb response","invalid SpaceWeb token response","invalid Timeweb token response","missing SpaceWeb result":reason="format"
 case "SpaceWeb HTTP error","Timeweb HTTP error":reason="http"
 }
 http.Redirect(w,r,fmt.Sprintf("/hosting?api_error=%s&api_account=%d&api_reason=%s#hosting-account-%d",provider,aid,reason,aid),303)
}
func hostingAPIReasonMessage(reason string)string{
 switch reason{
 case "network":return " Не удалось установить соединение с API."
 case "auth":return " API отклонил запрос авторизации или доступа."
 case "billing":return " Не удалось обработать финансовые данные API."
 case "format":return " Получен неподдерживаемый формат ответа API."
 case "http":return " Сервер API вернул ошибку HTTP."
 }
 return ""
}
