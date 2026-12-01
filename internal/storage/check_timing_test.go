package storage

import (
	"context"
	"path/filepath"
	"testing"
)

func TestCheckTimingPersistence(t *testing.T){
	db,err:=Open(filepath.Join(t.TempDir(),"test.db"));if err!=nil{t.Fatal(err)};defer db.Close()
	id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
	if err=db.Record(context.Background(),id,Check{CheckedAt:"2026-12-01T00:00:00Z"});err!=nil{t.Fatal(err)}
	zero:=int64(0);first:=int64(25)
	if err=db.Record(context.Background(),id,Check{CheckedAt:"2026-12-01T00:01:00Z",Success:true,Code:200,Latency:30,Timing:&CheckTiming{DNSMS:&zero,TTFBMS:&first,RemoteIP:"::1",Redirects:1}});err!=nil{t.Fatal(err)}
	checks,err:=db.Checks(id,10);if err!=nil{t.Fatal(err)}
	if len(checks)!=2||checks[1].Timing!=nil||checks[0].Timing==nil{t.Fatalf("unexpected checks: %+v",checks)}
	v:=checks[0].Timing
	if v.DNSMS==nil||*v.DNSMS!=0||v.TLSMS!=nil||v.TTFBMS==nil||*v.TTFBMS!=25||v.IPVersion()!="IPv6"{t.Fatalf("unexpected timing: %+v",v)}
	if err=db.DeleteMonitor(id);err!=nil{t.Fatal(err)}
	var count int
	if err=db.QueryRow("SELECT COUNT(*) FROM check_timings").Scan(&count);err!=nil||count!=0{t.Fatalf("orphan timing: %d %v",count,err)}
}
