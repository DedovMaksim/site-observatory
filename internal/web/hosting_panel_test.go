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
 {"spaceweb",true,true,&zero,[]string{"2026-12-17","Бонусный баланс","2026-12-20","Автоматический через API","/hosting#hosting-account-1"},[]string{"Тариф Beget"}},
 {"spaceweb",false,false,nil,[]string{"Ручной","2026-12-20","/hosting#hosting-account-1"},nil},
 {"beget",true,false,nil,[]string{"Ручной","2026-12-20","/hosting#hosting-account-1"},nil},
 {"custom",true,false,nil,[]string{"Ручной","2026-12-20","/hosting#hosting-account-1"},nil},
 }{
 b:=storage.HostingBilling{Connected:tc.connected,Days:14}
 v:=view{CSRF:"test-csrf",HostingAPIAvailable:tc.available,HostingBindings:[]storage.HostingBinding{{Account:storage.HostingAccount{ID:1,Provider:tc.provider,Name:"test",Login:"demo"},Service:storage.HostingService{ID:1,Kind:"shared",Name:"shared",ManualExpiry:"2026-12-20",HasDate:true,DaysLeft:17},Billing:b,SpaceWeb:storage.SpaceWebBilling{HostingBilling:b,BonusBalance:tc.bonus,Status:"test",BlockDate:"2026-12-17"}}}}
 var out bytes.Buffer
 if e=templates.ExecuteTemplate(&out,"hosting-panel",v);e!=nil{t.Fatal(e)}
 for _,s:=range tc.want{if !strings.Contains(out.String(),s){t.Errorf("%s missing %q",tc.provider,s)}}
 for _,s:=range append(tc.absent, "name=\"api_password\"", "name=\"api_token\"", "name=\"spaceweb_password\"", "spaceweb_disconnect", "api_disconnect", "name=\"expiry\"", "Создать и привязать"){if strings.Contains(out.String(),s){t.Errorf("%s unexpected %q",tc.provider,s)}}
 }
}
