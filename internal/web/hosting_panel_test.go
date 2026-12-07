package web

import (
 "bytes"
 "path/filepath"
 "time"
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
 {"spaceweb",true,true,&zero,[]string{"17.12.2026","Бонусный баланс","20.12.2026","Автоматический через API","/hosting#hosting-service-1"},[]string{"Тариф Beget"}},
 {"spaceweb",false,false,nil,[]string{"Ручной","20.12.2026","/hosting#hosting-service-1"},nil},
 {"beget",true,false,nil,[]string{"Ручной","20.12.2026","/hosting#hosting-service-1"},nil},
 {"custom",true,false,nil,[]string{"Ручной","20.12.2026","/hosting#hosting-service-1"},nil},
 }{
 b:=storage.HostingBilling{Connected:tc.connected,Days:14}
 v:=view{CSRF:"test-csrf",HostingAPIAvailable:tc.available,HostingBindings:[]storage.HostingBinding{{Account:storage.HostingAccount{ID:1,Provider:tc.provider,Name:"test",Login:"demo"},Service:storage.HostingService{ID:1,Kind:"shared",Name:"shared",ManualExpiry:"2026-12-20",HasDate:true,DaysLeft:17},Billing:b,SpaceWeb:storage.SpaceWebBilling{HostingBilling:b,BonusBalance:tc.bonus,Status:"test",BlockDate:"2026-12-17"}}}}
 var out bytes.Buffer
 if e=templates.ExecuteTemplate(&out,"hosting-panel",v);e!=nil{t.Fatal(e)}
 for _,s:=range tc.want{if !strings.Contains(out.String(),s){t.Errorf("%s missing %q",tc.provider,s)}}
 for _,s:=range append(tc.absent, "name=\"api_password\"", "name=\"api_token\"", "name=\"spaceweb_password\"", "spaceweb_disconnect", "api_disconnect", "name=\"expiry\"", "Создать и привязать"){if strings.Contains(out.String(),s){t.Errorf("%s unexpected %q",tc.provider,s)}}
 }
}

func TestRegruMonitorBinding(t *testing.T){
 db,e:=storage.Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 mid,e:=db.CreateMonitor("Example","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 aid,e:=db.CreateHostingAccount(storage.HostingAccount{Provider:"reg.ru",Name:"Test",Login:"test"});if e!=nil{t.Fatal(e)}
 a,e:=db.HostingAccountByID(aid);if e!=nil{t.Fatal(e)}
 sid,e:=db.CreateHostingService(storage.HostingService{AccountID:aid,Name:"Local",Kind:"shared",ManualExpiry:"2027-02-01"});if e!=nil{t.Fatal(e)}
 if e=db.LinkMonitorHosting(mid,sid);e!=nil{t.Fatal(e)}
 now:=time.Now()
 snapshot:=storage.RegruBilling{Currency:"RUR",Services:[]storage.RegruService{{RemoteID:"123",Type:"srv_hosting_ispmgr",ExpirationDate:"2028-07-06"},{RemoteID:"124",Type:"srv_hosting_ispmgr",ExpirationDate:"2027-01-01"}}}
 if e=db.ConnectVerifiedRegru(a,"cipher",snapshot,now);e!=nil{t.Fatal(e)}
 s:=&Server{DB:db}
 tpl,e:=template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets,"templates/*.html");if e!=nil{t.Fatal(e)}
 render:=func()string{
  t.Helper()
  v:=view{Monitor:storage.Monitor{ID:mid}}
  s.loadHosting(&v)
  if v.HostingError!=""||len(v.HostingBindings)!=1{t.Fatalf("binding load: %s",v.HostingError)}
  var out bytes.Buffer
  if e:=tpl.ExecuteTemplate(&out,"hosting-panel",v);e!=nil{t.Fatal(e)}
  return out.String()
 }
 check:=func(got string,want,absent []string){
  t.Helper()
  for _,x:=range want{if !strings.Contains(got,x){t.Errorf("missing %q",x)}}
  for _,x:=range absent{if strings.Contains(got,x){t.Errorf("unexpected %q",x)}}
 }
 check(render(),[]string{"Не задано","01.02.2027","0.00 ₽"},[]string{"06.07.2028","01.01.2027"})
 if e=db.SetRegruLink(aid,sid,"123",now);e!=nil{t.Fatal(e)}
 check(render(),[]string{"06.07.2028","REG.RU API","Автоматический через API","01.02.2027"},[]string{"01.01.2027","Дней до блокировки"})
 cred,e:=db.RegruCredential(aid);if e!=nil{t.Fatal(e)}
 if e=db.SaveRegruRefresh(cred,storage.RegruBilling{},now,true);e!=nil{t.Fatal(e)}
 check(render(),[]string{"Ошибка синхронизации","Данные неактуальны","<dt>Источник даты</dt><dd>Вручную"},[]string{"Автоматический через API"})
 if e=db.SaveRegruRefresh(cred,snapshot,now.Add(-37*time.Hour),false);e!=nil{t.Fatal(e)}
 check(render(),[]string{"Данные устарели","<dt>Источник даты</dt><dd>Вручную"},[]string{"Автоматический через API"})
 snapshot.Services=snapshot.Services[1:]
 if e=db.SaveRegruRefresh(cred,snapshot,now,false);e!=nil{t.Fatal(e)}
 check(render(),[]string{"Услуга отсутствует в API","01.02.2027"},[]string{"06.07.2028","01.01.2027"})
 if e=db.DisconnectVerifiedRegru(a);e!=nil{t.Fatal(e)}
 check(render(),[]string{"API отключён","ID 123","01.02.2027"},[]string{"Баланс аккаунта","Автоматический через API"})
}
