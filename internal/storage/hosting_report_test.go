package storage

import (
 "context"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestHostingReportSeparateScopes(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"report.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 a,e:=db.CreateMonitor("a","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 b,e:=db.CreateMonitor("b","https://example.org",60,10,true);if e!=nil{t.Fatal(e)}
 if e=db.CreateMonitorHosting(a,HostingAccount{Provider:"beget",Name:"client"},HostingService{Name:"shared",Kind:"shared",ManualExpiry:"2026-12-15"});e!=nil{t.Fatal(e)}
 bindings,e:=db.HostingForMonitor(a);if e!=nil||len(bindings)!=1{t.Fatalf("%+v %v",bindings,e)}
 s:=bindings[0]
 if e=db.LinkMonitorHosting(b,s.Service.ID);e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,1,9,0,0,0,time.UTC)
 if e=db.ConnectHostingBilling(s.Account.ID,"cipher","Blog",12,7,now);e!=nil{t.Fatal(e)}
 tx,e:=db.Begin();if e!=nil{t.Fatal(e)};defer tx.Rollback()
 lines,e:=hostingReportLines(context.Background(),tx,now);if e!=nil{t.Fatal(e)}
 report:=strings.Join(lines,"\n")
 for _,want:=range []string{"Аккаунтов: 1 · услуг: 1 · сайтов: 2","Аккаунтов с API Beget: 1","Ручные даты: указано 1 из 1 услуг","Ручные сроки (услуги): 🟢 >30: 0 · 🟡 8–30: 1","Прогноз Beget (аккаунты): 🟢 >30: 0 · 🟡 8–30: 0 · 🟠 2–7: 1"}{if !strings.Contains(report,want){t.Fatalf("missing %q in %s",want,report)}}
}
