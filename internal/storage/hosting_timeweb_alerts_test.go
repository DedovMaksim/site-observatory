package storage

import (
 "context"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestTimewebHostingAlertsAndReport(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background()
 now:=time.Date(2026,12,11,9,0,0,0,time.UTC)
 if e=db.SaveTelegram(TelegramSettings{Enabled:true});e!=nil{t.Fatal(e)}
 mid,e:=db.CreateMonitor("test","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 if e=db.CreateMonitorHosting(mid,HostingAccount{Provider:"timeweb",Name:"client",Login:"demo"},HostingService{Name:"shared",Kind:"shared"});e!=nil{t.Fatal(e)}
 bindings,e:=db.HostingForMonitor(mid);if e!=nil||len(bindings)!=1{t.Fatalf("%v %v",bindings,e)}
 a:=bindings[0].Account
 bill:=TimewebBilling{HostingBilling:HostingBilling{Days:14,Balance:230,Plan:"20"},AvailableBalance:230,MonthlyFee:100,PlanExpiresDate:"2027-01-20"}
 if e=db.ConnectVerifiedTimeweb(a,"cipher",bill,now);e!=nil{t.Fatal(e)}
 count:=func(want int){t.Helper();var n int;if e:=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&n);e!=nil||n!=want{t.Fatalf("outbox=%d want %d: %v",n,want,e)}}
 report:=func(at time.Time)string{t.Helper();tx,e:=db.Begin();if e!=nil{t.Fatal(e)};defer tx.Rollback();lines,e:=hostingReportLines(ctx,tx,at);if e!=nil{t.Fatal(e)};return strings.Join(lines,"\n")}
 queue:=func(at time.Time){t.Helper();if e:=db.QueueHostingAlerts(ctx,at,true);e!=nil{t.Fatal(e)}}
 queue(now);queue(now);count(1)
 for _,want:=range []string{"Аккаунтов с API Timeweb: 1","Остаток Timeweb (аккаунты)","баланс 230.00 ₽","сайтов: 1"}{if !strings.Contains(report(now),want){t.Fatalf("missing %q",want)}}
 c,e:=db.TimewebCredential(a.ID);if e!=nil{t.Fatal(e)}
 at:=now.Add(time.Hour)
 if e=db.SaveTimewebRefresh(c,TimewebBilling{},at,true);e!=nil{t.Fatal(e)}
 queue(at);count(1)
 if !strings.Contains(report(at),"Ошибка синхронизации Timeweb"){t.Fatal("missing failure")}
 at=now.Add(2*time.Hour);bill.Days=7
 if e=db.SaveTimewebRefresh(c,bill,at,false);e!=nil{t.Fatal(e)}
 queue(at);count(2)
 at=now.Add(3*time.Hour);bill.Blocked=true
 if e=db.SaveTimewebRefresh(c,bill,at,false);e!=nil{t.Fatal(e)}
 queue(at);queue(at);count(3)
 if !strings.Contains(report(at),"Аккаунт Timeweb заблокирован"){t.Fatal("missing blocked status")}
 at=now.Add(50*time.Hour);queue(at);count(3)
 if !strings.Contains(report(at),"Данные API устарели"){t.Fatal("missing stale warning")}
}
