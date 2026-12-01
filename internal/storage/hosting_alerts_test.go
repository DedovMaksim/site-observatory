package storage

import("context";"testing";"time";"path/filepath")
func TestHostingAlertsDeduplicate(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 if e=db.SaveTelegram(TelegramSettings{Enabled:true});e!=nil{t.Fatal(e)}
 a,e:=db.CreateMonitor("a","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 b,e:=db.CreateMonitor("b","https://example.org",60,10,true);if e!=nil{t.Fatal(e)}
 if e=db.CreateMonitorHosting(a,HostingAccount{Provider:"beget",Name:"client"},HostingService{Name:"shared",Kind:"shared",ManualExpiry:"2026-12-15"});e!=nil{t.Fatal(e)}
 bindings,e:=db.HostingForMonitor(a);if e!=nil||len(bindings)!=1{t.Fatal(e)}
 s:=bindings[0];if e=db.LinkMonitorHosting(b,s.Service.ID);e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,1,9,0,0,0,time.UTC)
 if e=db.ConnectHostingBilling(s.Account.ID,"cipher","Blog",12,7,now);e!=nil{t.Fatal(e)}
 count:=func(want int){t.Helper();var n int;if e:=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&n);e!=nil||n!=want{t.Fatalf("outbox=%d want %d: %v",n,want,e)}}
 ctx:=context.Background()
 if e=db.QueueHostingAlerts(ctx,now,false);e!=nil{t.Fatal(e)};count(0)
 for i:=0;i<2;i++{if e=db.QueueHostingAlerts(ctx,now,true);e!=nil{t.Fatal(e)}}
 count(2)
 if e=db.QueueHostingAlerts(ctx,now.Add(7*24*time.Hour),true);e!=nil{t.Fatal(e)};count(3)
 if e=db.SetHostingManualExpiry(s.Service.ID,"2027-01-01");e!=nil{t.Fatal(e)}
 if e=db.QueueHostingAlerts(ctx,now.Add(7*24*time.Hour),true);e!=nil{t.Fatal(e)};count(4)
}
