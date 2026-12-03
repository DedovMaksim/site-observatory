package storage
import("testing";"path/filepath";"time";"context")
func TestHostingBillingPreservesLastGood(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 id,e:=db.CreateHostingAccount(HostingAccount{Provider:"beget",Name:"a",Login:"a"});if e!=nil{t.Fatal(e)}
 now:=time.Now()
 if e=db.ConnectHostingBilling(id,"cipher","Blog",123,14,now);e!=nil{t.Fatal(e)}
 c,e:=db.HostingCredential(id);if e!=nil{t.Fatal(e)}
 if e=db.SaveHostingRefresh(c,"",0,0,now.Add(time.Hour),true);e!=nil{t.Fatal(e)}
 b,e:=db.HostingBilling(id);if e!=nil||b.Balance!=123||b.Days!=14||b.LastError==""{t.Fatalf("%+v %v",b,e)}
 if e=db.ConnectHostingBilling(id,"newcipher","Blog",200,20,now);e!=nil{t.Fatal(e)}
 if e=db.SaveHostingRefresh(c,"old",0,0,now,false);e!=nil{t.Fatal(e)}
 b,e=db.HostingBilling(id);if e!=nil||b.Balance!=200{t.Fatalf("%+v %v",b,e)}
 if e=db.DisconnectHostingBilling(id);e!=nil{t.Fatal(e)}
 if _,e=db.HostingCredential(id);e==nil{t.Fatal("credential not removed")}
}

func TestHostingMonitoringWithoutBindings(t *testing.T) {
 db,e:=Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 now:=time.Date(2026,12,3,9,0,0,0,time.UTC)
 a,e:=db.CreateHostingAccount(HostingAccount{Provider:"beget",Name:"Standalone Beget",Login:"a"});if e!=nil{t.Fatal(e)}
 b,e:=db.CreateHostingAccount(HostingAccount{Provider:"spaceweb",Name:"Standalone SpaceWeb"});if e!=nil{t.Fatal(e)}
 if e=db.ConnectHostingBilling(a,"cipher","Blog",123,14,now);e!=nil{t.Fatal(e)}
 if e=db.ConnectSpaceWebBilling(b,"cipher",SpaceWebBilling{HostingBilling:HostingBilling{Days:14},Status:"test",BlockDate:"2026-12-17"},now);e!=nil{t.Fatal(e)}
 for _,item:=range []struct{id int64; due func(time.Time)([]int64,error)}{{a,db.DueHostingAccounts},{b,db.DueSpaceWebAccounts}}{
  ids,e:=item.due(now.Add(23*time.Hour));if e!=nil||len(ids)!=0{t.Fatalf("early refresh: %v %v",ids,e)}
  ids,e=item.due(now.Add(24*time.Hour));if e!=nil||len(ids)!=1||ids[0]!=item.id{t.Fatalf("due accounts: %v %v",ids,e)}
 }
 if _,e=db.CreateHostingService(HostingService{AccountID:a,Name:"Unlinked",Kind:"vps",ManualExpiry:"2026-12-17"});e!=nil{t.Fatal(e)}
 tx,e:=db.Begin();if e!=nil{t.Fatal(e)}
 values,e:=hostingExpiries(context.Background(),tx,now)
 tx.Rollback()
 if e!=nil||len(values)!=3{t.Fatalf("standalone expiry records: %v %v",values,e)}
 for _,v:=range values{if !v.Known||v.Count!=0{t.Fatalf("unexpected expiry: %+v",v)}}
 if e=db.SaveTelegram(TelegramSettings{Enabled:true});e!=nil{t.Fatal(e)}
 for i:=0;i<2;i++{if e=db.QueueHostingAlerts(context.Background(),now,true);e!=nil{t.Fatal(e)}}
 var count int
 if e=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&count);e!=nil||count!=3{t.Fatalf("standalone alerts: %d %v",count,e)}
}
