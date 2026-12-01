package storage

import (
 "testing"
 "time"
 "path/filepath"
 "errors"
 "database/sql"
)

func TestHostingCalendar(t *testing.T){
 now:=time.Date(2026,12,1,1,0,0,0,time.FixedZone("MSK",3*3600))
 for _,tc:=range []struct{date string;valid bool;days int}{
 {"2026-12-01",true,0},{"2026-11-30",true,-1},{"2026-12-08",true,7},{"2026-12-31",true,30},{"",false,0},{"2026-02-30",false,0},
 }{
 s:=HostingService{ManualExpiry:tc.date};s.Calculate(now)
 if s.HasDate!=tc.valid||s.DaysLeft!=tc.days{t.Fatalf("%s: %+v",tc.date,s)}
 }
}
func TestHostingExpiryBinding(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"hosting.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 a,e:=db.CreateMonitor("a","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 b,e:=db.CreateMonitor("b","https://example.org",60,10,true);if e!=nil{t.Fatal(e)}
 e=db.CreateMonitorHosting(a,HostingAccount{Provider:"beget",Name:"account"},HostingService{Name:"shared",Kind:"shared",ManualExpiry:"2027-01-01"});if e!=nil{t.Fatal(e)}
 v,e:=db.HostingForMonitor(a);if e!=nil||len(v)!=1||v[0].Service.ManualExpiry!="2027-01-01"{t.Fatalf("%+v %v",v,e)}
 sid:=v[0].Service.ID
 if e=db.SetMonitorHostingExpiry(b,sid,"2027-02-01");!errors.Is(e,sql.ErrNoRows){t.Fatalf("unbound update: %v",e)}
 if e=db.LinkMonitorHosting(b,sid);e!=nil{t.Fatal(e)}
 if e=db.SetMonitorHostingExpiry(b,sid,"2027-02-01");e!=nil{t.Fatal(e)}
 v,e=db.HostingForMonitor(a);if e!=nil||len(v)!=1||v[0].Service.ManualExpiry!="2027-02-01"{t.Fatalf("%+v %v",v,e)}
 if e=db.SetMonitorHostingExpiry(a,sid,"");e!=nil{t.Fatal(e)}
 v,e=db.HostingForMonitor(b);if e!=nil||len(v)!=1||v[0].Service.HasDate{t.Fatalf("%+v %v",v,e)}
}
