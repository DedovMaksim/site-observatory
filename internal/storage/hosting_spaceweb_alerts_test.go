package storage

import(
 "context"
 "path/filepath"
 "strings"
 "testing"
 "time"
)
func TestSpaceWebHostingAlertsAndReport(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background()
 now:=time.Date(2026,12,3,9,0,0,0,time.UTC)
 if e=db.SaveTelegram(TelegramSettings{Enabled:true});e!=nil{t.Fatal(e)}
 a,e:=db.CreateMonitor("a","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 b,e:=db.CreateMonitor("b","https://example.org",60,10,true);if e!=nil{t.Fatal(e)}
 if e=db.CreateMonitorHosting(a,HostingAccount{Provider:"spaceweb",Name:"client"},HostingService{Name:"shared",Kind:"shared"});e!=nil{t.Fatal(e)}
 bindings,e:=db.HostingForMonitor(a);if e!=nil||len(bindings)!=1{t.Fatalf("%v %v",bindings,e)}
 s:=bindings[0];if e=db.LinkMonitorHosting(b,s.Service.ID);e!=nil{t.Fatal(e)}
 bill:=SpaceWebBilling{HostingBilling:HostingBilling{Days:14},Status:"test",BlockDate:"2026-12-17"}
 if e=db.ConnectSpaceWebBilling(s.Account.ID,"cipher",bill,now);e!=nil{t.Fatal(e)}
 count:=func(want int){t.Helper();var n int;if e:=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&n);e!=nil||n!=want{t.Fatalf("outbox=%d want %d: %v",n,want,e)}}
 report:=func(at time.Time)string{t.Helper();tx,e:=db.Begin();if e!=nil{t.Fatal(e)};defer tx.Rollback();lines,e:=hostingReportLines(ctx,tx,at);if e!=nil{t.Fatal(e)};return strings.Join(lines,"\n")}
 for i:=0;i<2;i++{if e=db.QueueHostingAlerts(ctx,now,true);e!=nil{t.Fatal(e)}};count(1)
 for _,want:=range []string{"Аккаунтов с API SpaceWeb: 1","17.12.2026","баланс 0.00 ₽","статус: тестовый","сайтов: 2"}{if !strings.Contains(report(now),want){t.Fatalf("missing %q",want)}}
 c,e:=db.SpaceWebCredential(s.Account.ID);if e!=nil{t.Fatal(e)}
 if e=db.SaveSpaceWebRefresh(c,SpaceWebBilling{},now.Add(time.Hour),true);e!=nil{t.Fatal(e)}
 if e=db.QueueHostingAlerts(ctx,now.Add(time.Hour),true);e!=nil{t.Fatal(e)};count(1)
 if !strings.Contains(report(now.Add(time.Hour)),"Ошибка синхронизации SpaceWeb"){t.Fatal("missing failure")}
 bill.Days=7
 if e=db.SaveSpaceWebRefresh(c,bill,now.Add(7*24*time.Hour),false);e!=nil{t.Fatal(e)}
 if e=db.QueueHostingAlerts(ctx,now.Add(7*24*time.Hour),true);e!=nil{t.Fatal(e)};count(2)
 if e=db.QueueHostingAlerts(ctx,now.Add(9*24*time.Hour),true);e!=nil{t.Fatal(e)};count(2)
 if !strings.Contains(report(now.Add(9*24*time.Hour)),"Данные API устарели"){t.Fatal("missing stale warning")}
}
