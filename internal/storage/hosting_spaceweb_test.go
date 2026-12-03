package storage

import (
 "database/sql"
 "errors"
 "path/filepath"
 "testing"
 "time"
)

func TestSpaceWebStorageIsolation(t *testing.T){
 path:=filepath.Join(t.TempDir(),"observatory.db")
 db,e:=Open(path);if e!=nil{t.Fatal(e)}
 defer func(){db.Close()}()
 now:=time.Date(2026,12,3,9,0,0,0,time.UTC)
 mid,e:=db.CreateMonitor("test","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 if e=db.CreateMonitorHosting(mid,HostingAccount{Provider:"spaceweb",Name:"test"},HostingService{Name:"shared",Kind:"shared",ManualExpiry:"2026-12-20"});e!=nil{t.Fatal(e)}
 bindings,e:=db.HostingForMonitor(mid);if e!=nil||len(bindings)!=1{t.Fatalf("%v %v",bindings,e)}
 id:=bindings[0].Account.ID
 beget,e:=db.CreateHostingAccount(HostingAccount{Provider:"beget",Name:"other"});if e!=nil{t.Fatal(e)}
 if e=db.ConnectHostingBilling(beget,"beget-cipher","Blog",123,20,now);e!=nil{t.Fatal(e)}
 b:=SpaceWebBilling{HostingBilling:HostingBilling{Balance:0,Days:14},Status:"test",BlockDate:"2026-12-17"}
 if e=db.ConnectSpaceWebBilling(beget,"wrong",b,now);e==nil{t.Fatal("cross-provider write accepted")}
 if e=db.ConnectSpaceWebBilling(id,"cipher-one",b,now);e!=nil{t.Fatal(e)}
 got,e:=db.SpaceWebBilling(id);if e!=nil||!got.Connected||got.BonusBalance!=nil||got.Days!=14||got.BlockDate!="2026-12-17"{t.Fatalf("%+v %v",got,e)}
 if _,e=db.HostingCredential(id);!errors.Is(e,sql.ErrNoRows){t.Fatal("SpaceWeb exposed as Beget")}
 if _,e=db.SpaceWebCredential(beget);!errors.Is(e,sql.ErrNoRows){t.Fatal("Beget exposed as SpaceWeb")}
 if _,e=db.SpaceWebAccountForMonitor(mid,beget);!errors.Is(e,sql.ErrNoRows){t.Fatal("unlinked provider accepted")}
 if _,e=db.SpaceWebAccountForMonitor(mid,id);e!=nil{t.Fatal(e)}
 ids,e:=db.DueSpaceWebAccounts(now.Add(24*time.Hour));if e!=nil||len(ids)!=1||ids[0]!=id{t.Fatalf("%v %v",ids,e)}
 c,e:=db.SpaceWebCredential(id);if e!=nil{t.Fatal(e)}
 if e=db.SaveSpaceWebRefresh(c,SpaceWebBilling{},now.Add(time.Hour),true);e!=nil{t.Fatal(e)}
 got,e=db.SpaceWebBilling(id);if e!=nil||got.LastError==""||got.Days!=14||got.CheckedAt!=now.Format(time.RFC3339){t.Fatalf("%+v %v",got,e)}
 zero:=0.0;b.BonusBalance=&zero;b.Days=13
 if e=db.ConnectSpaceWebBilling(id,"cipher-two",b,now.Add(time.Hour));e!=nil{t.Fatal(e)}
 if e=db.SaveSpaceWebRefresh(c,b,now.Add(2*time.Hour),false);!errors.Is(e,sql.ErrNoRows){t.Fatal("stale credential update accepted")}
 if e=db.Close();e!=nil{t.Fatal(e)}
 db,e=Open(path);if e!=nil{t.Fatal(e)}
 got,e=db.SpaceWebBilling(id);if e!=nil||got.BonusBalance==nil||*got.BonusBalance!=0||got.Days!=13||got.LastError!=""{t.Fatalf("%+v %v",got,e)}
 old,e:=db.HostingBilling(beget);if e!=nil||old.Balance!=123||old.Plan!="Blog"{t.Fatalf("%+v %v",old,e)}
 bindings,e=db.HostingForMonitor(mid);if e!=nil||len(bindings)!=1||bindings[0].Service.ManualExpiry!="2026-12-20"{t.Fatalf("%v %v",bindings,e)}
 if e=db.DisconnectHostingBilling(id);e!=nil{t.Fatal(e)}
 var n int
 if e=db.QueryRow("SELECT COUNT(*) FROM hosting_spaceweb_details WHERE account_id=?",id).Scan(&n);e!=nil||n!=0{t.Fatalf("details not deleted: %d %v",n,e)}
}
