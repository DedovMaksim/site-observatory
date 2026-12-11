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
 for i:=range v.HostingBindings{b:=&v.HostingBindings[i]; if b.Account.Provider=="beget" {billing,e:=s.DB.HostingBilling(b.Account.ID);if e==nil{b.Billing=billing}else if !errors.Is(e,sql.ErrNoRows){v.HostingError="Не удалось загрузить данные API"}}}
 for i:=range v.HostingBindings{b:=&v.HostingBindings[i];if b.Account.Provider=="spaceweb"{billing,e:=s.DB.SpaceWebBilling(b.Account.ID);if e==nil{b.SpaceWeb=billing;b.Billing=billing.HostingBilling}else if !errors.Is(e,sql.ErrNoRows){v.HostingError="Не удалось загрузить данные SpaceWeb API"}}}
 for i:=range v.HostingBindings{
  binding:=&v.HostingBindings[i]
  if binding.Account.Provider=="timeweb" && binding.Service.Kind=="shared"{
   billing,e:=s.DB.TimewebBilling(binding.Account.ID)
   if e==nil{binding.Timeweb=billing;binding.Billing=billing.HostingBilling}else if !errors.Is(e,sql.ErrNoRows){v.HostingError="Не удалось загрузить данные Timeweb API"}
  }
  if binding.Account.Provider=="firstvds"&&binding.Service.Kind=="vps"{
   if e:=s.loadFirstVDSBinding(binding,now);e!=nil{v.HostingError="Не удалось загрузить данные FirstVDS API"}
  }
  if binding.Account.Provider=="reg.ru"{
   if e:=s.loadRegruBinding(binding,now);e!=nil{v.HostingError="Не удалось загрузить данные REG.RU API"}
  }
  binding.APIState=hostingBindingAPIState(binding.Billing,now)
 }
 v.HostingOptions,err=s.DB.HostingServices()
 if err!=nil {v.HostingError="Не удалось загрузить список услуг";return}
 linked:=make(map[int64]bool)
 for _,b:=range v.HostingBindings{linked[b.Service.ID]=true}
 options:=v.HostingOptions[:0]
 for _,b:=range v.HostingOptions{if !linked[b.Service.ID]{options=append(options,b)}}
 v.HostingOptions=options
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
 case "link","unlink":
  sid,e:=strconv.ParseInt(r.PostForm.Get("service_id"),10,64)
  if e!=nil||sid<=0{http.Error(w,"Некорректная услуга",400);return}
  if r.PostForm.Get("action")=="link"{err=s.DB.LinkMonitorHosting(m.ID,sid)}else{err=s.DB.UnlinkMonitorHosting(m.ID,sid)}
 default:http.Error(w,"Неизвестное действие",400);return
 }
 if err!=nil{http.Error(w,"Не удалось сохранить настройки хостинга",500);return}
 http.Redirect(w,r,fmt.Sprintf("/monitors/%d#hosting-title",m.ID),303)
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

 // A connected account does not imply a known deadline for every local service.
 // Resolve only the explicit remote ID and use the same snapshot for its data.
func(s *Server) loadRegruBinding(b *storage.HostingBinding,now time.Time)error{
 snapshot,e:=s.DB.RegruBilling(b.Account.ID)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){return e}
 links,e:=s.DB.RegruLinks(b.Account.ID)
 if e!=nil{return e}
 b.Billing=snapshot.HostingBilling
 b.RegruCurrency=snapshot.Currency
 if b.RegruCurrency=="RUR"||b.RegruCurrency=="RUB"{b.RegruCurrency="₽"}
 for _,link:=range links{
  if link.ServiceID!=b.Service.ID{continue}
  b.RegruLink=storage.RegruLink{ServiceID:link.ServiceID,RemoteID:link.RemoteID}
  for _,remote:=range snapshot.Services{
   if remote.RemoteID!=link.RemoteID{continue}
   b.RegruLink.Found=true
   b.RegruLink.Remote=remote
   b.RegruDate=storage.HostingService{ManualExpiry:remote.ExpirationDate}
   b.RegruDate.Calculate(now)
   break
  }
  break
 }
 return nil
}
func hostingBindingAPIState(b storage.HostingBilling,now time.Time)string{
 if !b.Connected{return "API отключён"}
 if b.LastError!=""{return "Ошибка синхронизации"}
 checked,e:=time.Parse(time.RFC3339,b.CheckedAt)
 if e!=nil||checked.After(now)||now.Sub(checked)>36*time.Hour{return "Данные устарели"}
 return "Подключён"
}

func(s *Server) loadFirstVDSBinding(b *storage.HostingBinding,now time.Time)error{
 snapshot,e:=s.DB.FirstVDSBilling(b.Account.ID)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){return e}
 links,e:=s.DB.FirstVDSLinks(b.Account.ID)
 if e!=nil{return e}
 b.Billing=storage.HostingBilling{Connected:snapshot.Connected,CheckedAt:snapshot.CheckedAt,LastError:snapshot.LastError}
 for _,link:=range links{
  if link.ServiceID!=b.Service.ID{continue}
  b.FirstVDSLink=storage.FirstVDSLink{ServiceID:link.ServiceID,RemoteID:link.RemoteID}
  for _,remote:=range snapshot.Services{
   if remote.RemoteID!=link.RemoteID{continue}
   b.FirstVDSLink.Found=true
   b.FirstVDSLink.Remote=remote
   b.FirstVDSDate=storage.HostingService{ManualExpiry:remote.ExpirationDate}
   b.FirstVDSDate.Calculate(now)
   break
  }
  break
 }
 return nil
}
