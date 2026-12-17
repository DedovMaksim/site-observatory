package storage

import("strings";"context";"testing";"time";"path/filepath")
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
 if _,e=db.Exec("UPDATE notification_preferences SET hosting=0 WHERE id=1");e!=nil{t.Fatal(e)}
 if e=db.QueueHostingAlerts(ctx,now,true);e!=nil{t.Fatal(e)};count(0)
 if _,e=db.Exec("UPDATE notification_preferences SET hosting=1 WHERE id=1");e!=nil{t.Fatal(e)}
 for i:=0;i<2;i++{if e=db.QueueHostingAlerts(ctx,now,true);e!=nil{t.Fatal(e)}}
 count(2)
 if e=db.QueueHostingAlerts(ctx,now.Add(7*24*time.Hour),true);e!=nil{t.Fatal(e)};count(3)
 if e=db.SetHostingManualExpiry(s.Service.ID,"2027-01-01");e!=nil{t.Fatal(e)}
 if e=db.QueueHostingAlerts(ctx,now.Add(7*24*time.Hour),true);e!=nil{t.Fatal(e)};count(4)
}

func TestRegruAlertsAndReport(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 if e=db.SaveTelegram(TelegramSettings{Enabled:true});e!=nil{t.Fatal(e)}
 ctx:=context.Background()
 now:=time.Date(2026,12,6,9,0,0,0,time.UTC)
 makeAccount:=func(name string)HostingAccount{
  id,err:=db.CreateHostingAccount(HostingAccount{Provider:"reg.ru",Name:name,Login:name});if err!=nil{t.Fatal(err)}
  a,err:=db.HostingAccountByID(id);if err!=nil{t.Fatal(err)};return a
 }
 a,empty:=makeAccount("client"),makeAccount("empty")
 b:=RegruBilling{Currency:"RUR",Services:[]RegruService{{RemoteID:"123",Type:"srv_hosting_ispmgr",ExpirationDate:"2026-12-20"},{RemoteID:"124",Type:"srv_hosting_ispmgr",ExpirationDate:"2026-12-13"},{RemoteID:"125",Type:"srv_hosting_ispmgr"}}}
 if e=db.ConnectVerifiedRegru(a,"cipher",b,now);e!=nil{t.Fatal(e)}
 if e=db.ConnectVerifiedRegru(empty,"cipher",RegruBilling{Currency:"RUR",Services:[]RegruService{}},now);e!=nil{t.Fatal(e)}
 count:=func(want int){t.Helper();var n int;if e:=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&n);e!=nil||n!=want{t.Fatalf("outbox=%d want %d: %v",n,want,e)}}
 for i:=0;i<2;i++{if e=db.QueueHostingAlerts(ctx,now,true);e!=nil{t.Fatal(e)}}
 count(2)
 report:=func(at time.Time)string{
  tx,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer tx.Rollback()
  lines,err:=hostingReportLines(ctx,tx,at);if err!=nil{t.Fatal(err)};return strings.Join(lines,"\n")
 }
 got:=report(now)
 for _,want:=range []string{"Аккаунтов с API REG.RU: 2","Сроки REG.RU (услуги API)","ID 123","ID 124","ID 125"}{if !strings.Contains(got,want){t.Errorf("report missing %q",want)}}
 if e=db.QueueHostingAlerts(ctx,now.Add(7*24*time.Hour),true);e!=nil{t.Fatal(e)};count(2)
 c,e:=db.RegruCredential(a.ID);if e!=nil{t.Fatal(e)}
 later:=now.Add(7*24*time.Hour)
 if e=db.SaveRegruRefresh(c,b,later,false);e!=nil{t.Fatal(e)}
 if e=db.QueueHostingAlerts(ctx,later,true);e!=nil{t.Fatal(e)};count(4)
 if e=db.SaveRegruRefresh(c,RegruBilling{},later.Add(time.Hour),true);e!=nil{t.Fatal(e)}
 if e=db.QueueHostingAlerts(ctx,later.Add(time.Hour),true);e!=nil{t.Fatal(e)};count(4)
 got=report(later.Add(time.Hour))
 if !strings.Contains(got,"Ошибка синхронизации REG.RU"){t.Fatal("missing synchronization error")}
 if e=db.DeleteHostingAccount(a.ID);e!=nil{t.Fatal(e)}
 var n int
 if e=db.QueryRow("SELECT COUNT(*) FROM hosting_alert_state WHERE scope LIKE 'regru:%' AND entity_id=?",a.ID).Scan(&n);e!=nil||n!=0{t.Fatalf("orphan state: %d %v",n,e)}
}
