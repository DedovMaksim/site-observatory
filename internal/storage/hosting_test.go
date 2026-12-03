package storage

import (
	"path/filepath"
 "errors"
 "database/sql"
 "time"
	"testing"
)

func TestHostingAccountIsolation(t *testing.T) {
	path:=filepath.Join(t.TempDir(),"hosting.db")
	db,err:=Open(path);if err!=nil{t.Fatal(err)}
	defer func(){db.Close()}()
	a,err:=db.CreateHostingAccount(HostingAccount{Provider:"Beget",Name:"Client A",Login:"a"});if err!=nil{t.Fatal(err)}
	b,err:=db.CreateHostingAccount(HostingAccount{Provider:"Beget",Name:"Client B",Login:"b"});if err!=nil{t.Fatal(err)}
	sa,err:=db.CreateHostingService(HostingService{AccountID:a,Name:"Shared",Kind:"shared",ManualExpiry:"2027-01-01"});if err!=nil{t.Fatal(err)}
	sb,err:=db.CreateHostingService(HostingService{AccountID:b,Name:"Shared",Kind:"shared",ManualExpiry:"2027-02-01"});if err!=nil{t.Fatal(err)}
	var monitors []int64
	for _,url:=range []string{"https://example.com","https://example.org","https://example.net"} {
		id,err:=db.CreateMonitor(url,url,60,10,true);if err!=nil{t.Fatal(err)}
		monitors=append(monitors,id)
	}
	for i,service:=range []int64{sa,sb,sa}{
		if err=db.LinkMonitorHosting(monitors[i],service);err!=nil{t.Fatal(err)}
		if err=db.LinkMonitorHosting(monitors[i],service);err!=nil{t.Fatal(err)}
	}
	if err=db.SetHostingManualExpiry(sa,"2027-03-01");err!=nil{t.Fatal(err)}
	if err=db.SetHostingManualExpiry(sa,"2027-02-30");err==nil{t.Fatal("invalid date accepted")}
	if err=db.Close();err!=nil{t.Fatal(err)}
	db,err=Open(path);if err!=nil{t.Fatal(err)}
	for i,want:=range []string{"2027-03-01","2027-02-01","2027-03-01"}{
		v,err:=db.HostingForMonitor(monitors[i])
		if err!=nil||len(v)!=1||v[0].Service.ManualExpiry!=want{t.Fatalf("binding %d: %+v %v",i,v,err)}
	}
	if err=db.DeleteMonitor(monitors[0]);err!=nil{t.Fatal(err)}
	v,err:=db.HostingForMonitor(monitors[2]);if err!=nil||len(v)!=1{t.Fatalf("shared service lost: %+v %v",v,err)}
	if err=db.LinkMonitorHosting(monitors[2],99999);err==nil{t.Fatal("nonexistent service accepted")}
	if err=db.UnlinkMonitorHosting(monitors[2],sa);err!=nil{t.Fatal(err)}
	v,err=db.HostingForMonitor(monitors[2]);if err!=nil||len(v)!=0{t.Fatalf("unlink failed: %+v %v",v,err)}
}

func TestDeleteHostingAccountGuard(t *testing.T) {
 db,err:=Open(filepath.Join(t.TempDir(),"hosting.db"));if err!=nil{t.Fatal(err)}
 defer db.Close()
 aid,err:=db.CreateHostingAccount(HostingAccount{Provider:"spaceweb",Name:"Delete test"});if err!=nil{t.Fatal(err)}
 sid,err:=db.CreateHostingService(HostingService{AccountID:aid,Name:"Shared",Kind:"shared"});if err!=nil{t.Fatal(err)}
 mid,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 if err=db.LinkMonitorHosting(mid,sid);err!=nil{t.Fatal(err)}
 if err=db.ConnectSpaceWebBilling(aid,"test-cipher",SpaceWebBilling{HostingBilling:HostingBilling{Days:14},Status:"test",BlockDate:"2027-01-01"},time.Now());err!=nil{t.Fatal(err)}
 for _,item:=range []struct{scope string;id int64}{{"manual",sid},{"spaceweb",aid}}{
  if _,err=db.Exec("INSERT INTO hosting_alert_state(scope,entity_id,cycle,level) VALUES(?,?,'test',14)",item.scope,item.id);err!=nil{t.Fatal(err)}
 }
 if err=db.DeleteHostingAccount(aid);!errors.Is(err,ErrHostingAccountLinked){t.Fatalf("expected linked guard, got %v",err)}
 if _,err=db.SpaceWebBilling(aid);err!=nil{t.Fatal(err)}
 if err=db.UnlinkMonitorHosting(mid,sid);err!=nil{t.Fatal(err)}
 if err=db.DeleteHostingAccount(aid);err!=nil{t.Fatal(err)}
 for _,table:=range []string{"hosting_accounts","hosting_services","hosting_billing","hosting_spaceweb_details","hosting_alert_state"}{
  var count int
  if err=db.QueryRow("SELECT COUNT(*) FROM "+table).Scan(&count);err!=nil||count!=0{t.Fatalf("%s: count=%d err=%v",table,count,err)}
 }
 if _,err=db.Monitor(mid);err!=nil{t.Fatalf("monitor removed: %v",err)}
 if err=db.DeleteHostingAccount(aid);!errors.Is(err,sql.ErrNoRows){t.Fatalf("expected missing account, got %v",err)}
}

func TestDeleteHostingServiceGuard(t *testing.T) {
 db,err:=Open(filepath.Join(t.TempDir(),"hosting.db"));if err!=nil{t.Fatal(err)}
 defer db.Close()
 aid,err:=db.CreateHostingAccount(HostingAccount{Provider:"spaceweb",Name:"Account"});if err!=nil{t.Fatal(err)}
 other,err:=db.CreateHostingAccount(HostingAccount{Provider:"beget",Name:"Other"});if err!=nil{t.Fatal(err)}
 sid,err:=db.CreateHostingService(HostingService{AccountID:aid,Name:"First",Kind:"shared"});if err!=nil{t.Fatal(err)}
 keep,err:=db.CreateHostingService(HostingService{AccountID:aid,Name:"Second",Kind:"shared"});if err!=nil{t.Fatal(err)}
 mid,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 if err=db.ConnectSpaceWebBilling(aid,"test-cipher",SpaceWebBilling{HostingBilling:HostingBilling{Days:14},Status:"test",BlockDate:"2027-01-01"},time.Now());err!=nil{t.Fatal(err)}
 for _,item:=range []struct{scope string;id int64}{{"manual",sid},{"manual",keep},{"spaceweb",aid}}{
  if _,err=db.Exec("INSERT INTO hosting_alert_state(scope,entity_id,cycle,level) VALUES(?,?,'test',14)",item.scope,item.id);err!=nil{t.Fatal(err)}
 }
 if err=db.ChangeHostingServiceMonitor(other,sid,mid,true);!errors.Is(err,sql.ErrNoRows){t.Fatalf("cross-account link: %v",err)}
 for _,service:=range []int64{sid,sid,keep}{if err=db.ChangeHostingServiceMonitor(aid,service,mid,true);err!=nil{t.Fatal(err)}}
 if err=db.DeleteHostingService(other,sid);!errors.Is(err,sql.ErrNoRows){t.Fatalf("cross-account delete: %v",err)}
 if err=db.DeleteHostingService(aid,sid);!errors.Is(err,ErrHostingServiceLinked){t.Fatalf("linked delete: %v",err)}
 if err=db.ChangeHostingServiceMonitor(aid,sid,mid,false);err!=nil{t.Fatal(err)}
 if err=db.DeleteHostingService(aid,sid);err!=nil{t.Fatal(err)}
 if err=db.DeleteHostingService(aid,sid);!errors.Is(err,sql.ErrNoRows){t.Fatalf("missing service: %v",err)}
 bindings,err:=db.HostingForMonitor(mid);if err!=nil||len(bindings)!=1||bindings[0].Service.ID!=keep{t.Fatalf("other binding lost: %+v %v",bindings,err)}
 if _,err=db.SpaceWebBilling(aid);err!=nil{t.Fatal(err)}
 var count int
 if err=db.QueryRow("SELECT COUNT(*) FROM hosting_alert_state WHERE scope='manual' AND entity_id=?",sid).Scan(&count);err!=nil||count!=0{t.Fatalf("deleted alert state: %d %v",count,err)}
 if err=db.QueryRow("SELECT COUNT(*) FROM hosting_alert_state").Scan(&count);err!=nil||count!=2{t.Fatalf("remaining alert state: %d %v",count,err)}
 if _,err=db.Monitor(mid);err!=nil{t.Fatal(err)}
}
