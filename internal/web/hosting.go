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
  provider:=strings.TrimSpace(r.PostForm.Get("provider"))
  name:=strings.TrimSpace(r.PostForm.Get("account"))
  login:=strings.TrimSpace(r.PostForm.Get("login"))
  service:=strings.TrimSpace(r.PostForm.Get("service"))
  kind:=r.PostForm.Get("kind")
  date:=strings.TrimSpace(r.PostForm.Get("expiry"))
  if !storage.ValidHostingDate(date){http.Error(w,"Некорректная дата оплаты",400);return}
  if provider==""||name==""||service==""||len(provider)>100||len(name)>150||len(login)>150||len(service)>150 {http.Error(w,"Проверьте поля хостинга",400);return}
  switch kind{case "shared","vps","dedicated","other":default:http.Error(w,"Неизвестный тип услуги",400);return}
  err=s.DB.CreateMonitorHosting(m.ID,storage.HostingAccount{Provider:provider,Name:name,Login:login},storage.HostingService{Name:service,Kind:kind,ManualExpiry:date})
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
