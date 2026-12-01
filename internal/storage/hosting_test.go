package storage

import (
	"path/filepath"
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
