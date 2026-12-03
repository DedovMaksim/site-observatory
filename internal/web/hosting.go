package web

import (
 "fmt"
 "database/sql"
 "errors"
 "os"
 "time"
 "net/http"
 "strconv"
 "strings"
 "example.com/site-observatory/internal/hosting"
 "example.com/site-observatory/internal/storage"
)

func(s *Server) loadHosting(v *view){
 var err error
 v.HostingBindings,err=s.DB.HostingForMonitor(v.Monitor.ID)
 if err!=nil {v.HostingError="Не удалось загрузить услуги хостинга";return}
 zone:=os.Getenv("APP_TIMEZONE")
 if zone==""{zone="Europe/Moscow"}
 loc,e:=time.LoadLocation(zone);if e!=nil{loc=time.UTC}
 now:=time.Now().In(loc)
 for i:=range v.HostingBindings{v.HostingBindings[i].Service.Calculate(now)}
 v.HostingAPIAvailable=s.Hosting!=nil
 for i:=range v.HostingBindings{b:=&v.HostingBindings[i]; if b.Account.Provider=="beget" && b.Service.Kind=="shared" {billing,e:=s.DB.HostingBilling(b.Account.ID);if e==nil{b.Billing=billing}else if !errors.Is(e,sql.ErrNoRows){v.HostingError="Не удалось загрузить данные API"}}}
 for i:=range v.HostingBindings{b:=&v.HostingBindings[i];if b.Account.Provider=="spaceweb"&&b.Service.Kind=="shared"{billing,e:=s.DB.SpaceWebBilling(b.Account.ID);if e==nil{b.SpaceWeb=billing;b.Billing=billing.HostingBilling}else if !errors.Is(e,sql.ErrNoRows){v.HostingError="Не удалось загрузить данные SpaceWeb API"}}}
 v.HostingOptions,err=s.DB.HostingServices()
 if err!=nil {v.HostingError="Не удалось загрузить список услуг"}
}

func(s *Server) hostingDetect(w http.ResponseWriter,r *http.Request){
 m,ok:=s.fetch(w,r);if !ok{return}
 v:=view{Title:"Хостинг — "+m.Name,Monitor:m}
 s.loadHosting(&v)
 suggestion,err:=hosting.Detect(r.Context(),m.URL,nil)
 if err!=nil {v.HostingError="Не удалось определить DNS-провайдера"} else {v.HostingSuggested=suggestion.Provider;v.HostingDNS=suggestion.DNSProvider}
 s.render(w,r,"hosting-detect.html",v)
}

func(s *Server) hostingChange(w http.ResponseWriter,r *http.Request){
 m,ok:=s.fetch(w,r);if !ok{return}
 var err error
 switch r.PostForm.Get("action"){
 case "create":
  provider,e:=resolveHostingProvider(r.PostForm.Get("provider"),r.PostForm.Get("provider_custom"))
  if e!=nil{http.Error(w,"Выберите провайдера или укажите его название",400);return}
  name:=strings.TrimSpace(r.PostForm.Get("account"))
  login:=strings.TrimSpace(r.PostForm.Get("login"))
  service:=strings.TrimSpace(r.PostForm.Get("service"))
  kind:=r.PostForm.Get("kind")
  date:=strings.TrimSpace(r.PostForm.Get("expiry"))
  if !storage.ValidHostingDate(date){http.Error(w,"Некорректная дата оплаты",400);return}
  if provider==""||name==""||service==""||len(provider)>100||len(name)>150||len(login)>150||len(service)>150 {http.Error(w,"Проверьте поля хостинга",400);return}
  switch kind{case "shared","vps","dedicated","other":default:http.Error(w,"Неизвестный тип услуги",400);return}
  err=s.DB.CreateMonitorHosting(m.ID,storage.HostingAccount{Provider:provider,Name:name,Login:login},storage.HostingService{Name:service,Kind:kind,ManualExpiry:date})
 case "api_connect","api_disconnect","api_refresh":
  if s.Hosting==nil{http.Error(w,"Интеграция недоступна",503);return}
  aid,e:=strconv.ParseInt(r.PostForm.Get("account_id"),10,64)
  if e!=nil||aid<=0{http.Error(w,"Некорректный аккаунт",400);return}
  account,e:=s.DB.BegetAccountForMonitor(m.ID,aid);if e!=nil{http.NotFound(w,r);return}
  switch r.PostForm.Get("action"){
  case "api_connect":
   password:=r.PostForm.Get("api_password")
   if len(password)==0||len(password)>1024||account.Login==""{http.Error(w,"Нужен логин и отдельный API-пароль",400);return}
   err=s.Hosting.Connect(r.Context(),account,password)
  case "api_disconnect":err=s.Hosting.Disconnect(aid)
  case "api_refresh":err=s.Hosting.Refresh(r.Context(),aid)
  }
  if err!=nil{http.Error(w,"Не удалось выполнить операцию Beget API. Проверьте доступ и реквизиты.",400);return}
 case "spaceweb_connect","spaceweb_login","spaceweb_refresh","spaceweb_disconnect":
  if s.Hosting==nil{http.Error(w,"Интеграция недоступна",503);return}
  aid,e:=strconv.ParseInt(r.PostForm.Get("account_id"),10,64)
  if e!=nil||aid<=0{http.Error(w,"Некорректный аккаунт",400);return}
  account,e:=s.DB.SpaceWebAccountForMonitor(m.ID,aid);if e!=nil{http.NotFound(w,r);return}
  switch r.PostForm.Get("action"){
  case "spaceweb_connect":
   token:=strings.TrimSpace(r.PostForm.Get("api_token"))
   if token==""||len(token)>4096||strings.ContainsAny(token," \r\n\t"){http.Error(w,"Некорректный токен SpaceWeb",400);return}
   err=s.Hosting.ConnectSpaceWeb(r.Context(),account,token)
  case "spaceweb_login":
   login:=strings.TrimSpace(r.PostForm.Get("spaceweb_login"))
   password:=r.PostForm.Get("spaceweb_password")
   if login==""||len(login)>150||password==""||len(password)>1024{http.Error(w,"Укажите логин и пароль SpaceWeb",400);return}
   if account.Login!=""&&login!=account.Login{http.Error(w,"Логин должен совпадать с логином привязанного аккаунта",400);return}
   err=s.Hosting.ConnectSpaceWebLogin(r.Context(),account,login,password)
   if err!=nil{http.Error(w,"Не удалось получить или проверить токен SpaceWeb. Проверьте логин, пароль и доступность API. Существующее подключение и ручная дата не изменены.",400);return}
  case "spaceweb_refresh":err=s.Hosting.RefreshSpaceWeb(r.Context(),aid)
  case "spaceweb_disconnect":err=s.Hosting.Disconnect(aid)
  }
  if err!=nil{http.Error(w,"Не удалось выполнить операцию SpaceWeb API. Проверьте токен и доступность API. Ручная дата не изменена.",400);return}
 case "expiry":
  sid,e:=strconv.ParseInt(r.PostForm.Get("service_id"),10,64)
  date:=strings.TrimSpace(r.PostForm.Get("expiry"))
  if e!=nil||sid<=0||!storage.ValidHostingDate(date){http.Error(w,"Некорректная услуга или дата",400);return}
  err=s.DB.SetMonitorHostingExpiry(m.ID,sid,date)
  if errors.Is(err,sql.ErrNoRows){http.NotFound(w,r);return}
 case "link","unlink":
  sid,e:=strconv.ParseInt(r.PostForm.Get("service_id"),10,64)
  if e!=nil||sid<=0{http.Error(w,"Некорректная услуга",400);return}
  if r.PostForm.Get("action")=="link"{err=s.DB.LinkMonitorHosting(m.ID,sid)}else{err=s.DB.UnlinkMonitorHosting(m.ID,sid)}
 default:http.Error(w,"Неизвестное действие",400);return
 }
 if err!=nil{http.Error(w,"Не удалось сохранить настройки хостинга",500);return}
 http.Redirect(w,r,fmt.Sprintf("/monitors/%d#hosting-title",m.ID),303)
}

func(s *Server) hostingMatches(w http.ResponseWriter,r *http.Request){
 m,ok:=s.fetch(w,r);if !ok{return}
 if s.Hosting==nil{http.Error(w,"Интеграция недоступна",503);return}
 sid,e:=strconv.ParseInt(r.PostForm.Get("service_id"),10,64)
 if e!=nil||sid<=0{http.Error(w,"Некорректная услуга",400);return}
 bindings,e:=s.DB.HostingForMonitor(m.ID);if e!=nil{http.Error(w,"Ошибка базы данных",500);return}
 var aid int64
 var provider string
 for _,b:=range bindings{if b.Service.ID==sid&&b.Service.Kind=="shared"&&(b.Account.Provider=="beget"||b.Account.Provider=="spaceweb"){aid=b.Account.ID;provider=b.Account.Provider;break}}
 if aid==0{http.NotFound(w,r);return}
 v:=view{Title:"Сопоставление сайтов Beget",Monitor:m,HostingMatchService:sid}
 if provider=="spaceweb"{
  v.Title="Сопоставление технических доменов SpaceWeb"
  matches,e:=s.Hosting.MatchesSpaceWeb(r.Context(),aid,sid)
  if e!=nil{v.HostingError="Не удалось получить технические домены SpaceWeb"}else{v.HostingMatches=matches;v.HostingMatchDone=true}
 }else{
  matches,e:=s.Hosting.Matches(r.Context(),aid,sid)
  if e!=nil{v.HostingError="Не удалось получить список сайтов Beget"}else{v.HostingMatches=matches;v.HostingMatchDone=true}
 }
 s.render(w,r,"hosting-matches.html",v)
}

 // resolveHostingProvider accepts only known selector values or an explicit
 // custom name. Existing account records are not modified.
func resolveHostingProvider(value,custom string)(string,error){
 value=strings.ToLower(strings.TrimSpace(value))
 switch value{
 case "beget","spaceweb","reg.ru","timeweb","firstvds","machost","hostland":
  return value,nil
 case "other":
  custom=strings.ToLower(strings.TrimSpace(custom))
  if custom!=""&&len(custom)<=100{return custom,nil}
 }
 return "",errors.New("invalid hosting provider")
}
