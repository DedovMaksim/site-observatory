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
