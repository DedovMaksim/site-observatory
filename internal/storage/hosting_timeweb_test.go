package storage

import (
 "database/sql"
 "errors"
 "path/filepath"
 "testing"
 "time"
)

func TestTimewebManualFallback(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"observatory.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 now:=time.Date(2026,12,11,9,0,0,0,time.UTC)
 mid,e:=db.CreateMonitor("test","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 if e=db.CreateMonitorHosting(mid,HostingAccount{Provider:"timeweb",Name:"test",Login:"testlogin"},HostingService{Name:"shared",Kind:"shared",ManualExpiry:"2027-01-20"});e!=nil{t.Fatal(e)}
 checkManual:=func()HostingBinding{
  t.Helper()
  rows,e:=db.HostingForMonitor(mid);if e!=nil||len(rows)!=1||rows[0].Service.ManualExpiry!="2027-01-20"{t.Fatalf("manual binding lost: %+v %v",rows,e)}
  return rows[0]
 }
 a:=checkManual().Account
 if _,e=db.TimewebBilling(a.ID);!errors.Is(e,sql.ErrNoRows){t.Fatal("unexpected API connection",e)}
 snap:=TimewebBilling{HostingBilling:HostingBilling{Balance:1500,Days:45,Plan:"12"},AvailableBalance:1350,MonthlyFee:990,PlanExpiresDate:"2027-01-25"}
 other,e:=db.CreateHostingAccount(HostingAccount{Provider:"beget",Name:"other",Login:"other"});if e!=nil{t.Fatal(e)}
 wrong:=a;wrong.ID=other
 if e=db.ConnectVerifiedTimeweb(wrong,"cipher",snap,now);!errors.Is(e,sql.ErrNoRows){t.Fatal("cross-provider write",e)}
 if e=db.ConnectVerifiedTimeweb(a,"cipher-one",snap,now);e!=nil{t.Fatal(e)}
 checkManual()
 c,e:=db.TimewebCredential(a.ID);if e!=nil{t.Fatal(e)}
 if e=db.SaveTimewebRefresh(c,TimewebBilling{},now.Add(time.Hour),true);e!=nil{t.Fatal(e)}
 got,e:=db.TimewebBilling(a.ID);if e!=nil||got.LastError==""||got.Balance!=1500||got.MonthlyFee!=990||got.CheckedAt!=now.Format(time.RFC3339){t.Fatalf("snapshot lost: %+v %v",got,e)}
 checkManual()
 snap.Balance=1200
 if e=db.ConnectVerifiedTimeweb(a,"cipher-two",snap,now.Add(2*time.Hour));e!=nil{t.Fatal(e)}
 if e=db.SaveTimewebRefresh(c,snap,now.Add(3*time.Hour),false);!errors.Is(e,sql.ErrNoRows){t.Fatal("old credential accepted",e)}
 got,e=db.TimewebBilling(a.ID);if e!=nil||got.LastError!=""||got.Balance!=1200{t.Fatalf("reconnect failed: %+v %v",got,e)}
 c,e=db.TimewebCredential(a.ID);if e!=nil{t.Fatal(e)}
 if e=db.DisconnectHostingBilling(a.ID);e!=nil{t.Fatal(e)}
 checkManual()
 if _,e=db.TimewebCredential(a.ID);!errors.Is(e,sql.ErrNoRows){t.Fatal("credential retained",e)}
 if _,e=db.TimewebBilling(a.ID);!errors.Is(e,sql.ErrNoRows){t.Fatal("billing retained",e)}
 if e=db.SaveTimewebRefresh(c,snap,now.Add(4*time.Hour),false);!errors.Is(e,sql.ErrNoRows){t.Fatal("disconnected account resurrected",e)}
 var n int
 if e=db.QueryRow("SELECT COUNT(*) FROM hosting_timeweb_details WHERE account_id=?",a.ID).Scan(&n);e!=nil||n!=0{t.Fatal("details retained",n,e)}
}
