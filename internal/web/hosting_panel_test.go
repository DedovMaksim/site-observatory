package web

import (
 "bytes"
 "html/template"
 "strings"
 "testing"
 "example.com/site-observatory/internal/storage"
)

func TestHostingProviderPanel(t *testing.T){
 templates,e:=template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets,"templates/*.html")
 if e!=nil{t.Fatal(e)}
 zero:=0.0
 for _,tc:=range []struct{
 provider string
 available bool
 connected bool
 bonus *float64
 want,absent []string
 }{
 {"spaceweb",true,true,&zero,[]string{"spaceweb_login","name=\"spaceweb_password\"","spaceweb_connect","spaceweb_refresh","spaceweb_disconnect","2026-12-17","Бонусный баланс","2026-12-20","Резервная дата"},[]string{"name=\"api_password\"","Тариф Beget"}},
 {"spaceweb",false,false,nil,[]string{"Ручной","API временно недоступен","2026-12-20"},[]string{"name=\"api_token\""}},
 {"beget",true,false,nil,[]string{"name=\"api_password\"","2026-12-20"},[]string{"name=\"api_token\""}},
 {"custom",true,false,nil,[]string{"доступен ручной мониторинг","2026-12-20"},[]string{"name=\"api_token\"","name=\"api_password\""}},
 }{
 b:=storage.HostingBilling{Connected:tc.connected,Days:14}
 v:=view{CSRF:"test-csrf",HostingAPIAvailable:tc.available,HostingBindings:[]storage.HostingBinding{{Account:storage.HostingAccount{ID:1,Provider:tc.provider,Name:"test",Login:"demo"},Service:storage.HostingService{ID:1,Kind:"shared",Name:"shared",ManualExpiry:"2026-12-20",HasDate:true,DaysLeft:17},Billing:b,SpaceWeb:storage.SpaceWebBilling{HostingBilling:b,BonusBalance:tc.bonus,Status:"test",BlockDate:"2026-12-17"}}}}
 var out bytes.Buffer
 if e=templates.ExecuteTemplate(&out,"hosting-panel",v);e!=nil{t.Fatal(e)}
 for _,s:=range tc.want{if !strings.Contains(out.String(),s){t.Errorf("%s missing %q",tc.provider,s)}}
 for _,s:=range tc.absent{if strings.Contains(out.String(),s){t.Errorf("%s unexpected %q",tc.provider,s)}}
 }
}
