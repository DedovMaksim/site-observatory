package storage

import (
 "context"
 "database/sql"
 "errors"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "example.com/site-observatory/internal/hosting"
)

func TestFirstVDSStorageAndAlerts(t *testing.T){
 dir:=t.TempDir()
 db,e:=Open(filepath.Join(dir,"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background()
 now:=time.Date(2026,12,11,9,0,0,0,time.UTC)
 aid,e:=db.CreateHostingAccount(HostingAccount{Provider:"firstvds",Name:"Test",Login:"demo"});if e!=nil{t.Fatal(e)}
 a,e:=db.HostingAccountByID(aid);if e!=nil{t.Fatal(e)}
 other,e:=db.CreateHostingAccount(HostingAccount{Provider:"beget",Name:"Other",Login:"demo"});if e!=nil{t.Fatal(e)}
 vault,e:=hosting.OpenVault(dir);if e!=nil{t.Fatal(e)}
 cipher,e:=vault.Seal(aid,"test-password");if e!=nil{t.Fatal(e)}
 b:=FirstVDSBilling{Services:[]FirstVDSService{{RemoteID:"123",Name:"web",IP:"192.0.2.1",ExpirationDate:"2026-12-25"},{RemoteID:"124",ExpirationDate:"2026-12-18"},{RemoteID:"125"}}}
 if e=db.ConnectVerifiedFirstVDS(a,cipher,b,now);e!=nil{t.Fatal(e)}
 c,e:=db.FirstVDSCredential(aid);if e!=nil{t.Fatal(e)}
 plain,e:=vault.Unseal(aid,c.Ciphertext);if e!=nil||plain!="test-password"||c.Ciphertext==plain{t.Fatal("credential storage failed")}
 if _,e=vault.Unseal(other,c.Ciphertext);e==nil{t.Fatal("cross-account decryption")}
 wrong:=a;wrong.ID=other
 if e=db.ConnectVerifiedFirstVDS(wrong,cipher,b,now);!errors.Is(e,sql.ErrNoRows){t.Fatalf("cross-provider connect: %v",e)}
 sid,e:=db.CreateHostingService(HostingService{AccountID:aid,Name:"manual",Kind:"vps",ManualExpiry:"2027-03-01"});if e!=nil{t.Fatal(e)}
 if _,e=db.ImportFirstVDSService(aid,"124",now);!errors.Is(e,ErrFirstVDSUnmappedLocal){t.Fatalf("import guard: %v",e)}
 if e=db.SetFirstVDSLink(aid,sid,"123",now);e!=nil{t.Fatal(e)}
 imported,e:=db.ImportFirstVDSService(aid,"124",now);if e!=nil{t.Fatal(e)}
 if _,e=db.ImportFirstVDSService(aid,"124",now);!errors.Is(e,ErrFirstVDSAlreadyLinked){t.Fatalf("duplicate import: %v",e)}
 if e=db.SetFirstVDSLink(aid,imported,"123",now);!errors.Is(e,ErrFirstVDSAlreadyLinked){t.Fatalf("duplicate link: %v",e)}
 if e=db.SetFirstVDSLink(aid,sid,"125",now.Add(37*time.Hour));!errors.Is(e,ErrFirstVDSSnapshotStale){t.Fatalf("stale link: %v",e)}
 if e=db.UpdateHostingService(HostingService{ID:sid,AccountID:aid,Name:"manual",Kind:"shared"});e==nil{t.Fatal("mapped kind changed")}
 mid,e:=db.CreateMonitor("test","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 if e=db.LinkMonitorHosting(mid,sid);e!=nil{t.Fatal(e)}
 if e=db.SaveTelegram(TelegramSettings{Enabled:true});e!=nil{t.Fatal(e)}
 queue:=func(at time.Time,want int){t.Helper();if e:=db.QueueHostingAlerts(ctx,at,true);e!=nil{t.Fatal(e)};var n int;if e:=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&n);e!=nil||n!=want{t.Fatalf("outbox=%d want %d: %v",n,want,e)}}
 report:=func(at time.Time)string{t.Helper();tx,e:=db.Begin();if e!=nil{t.Fatal(e)};defer tx.Rollback();lines,e:=hostingReportLines(ctx,tx,at);if e!=nil{t.Fatal(e)};return strings.Join(lines,"\n")}
 queue(now,2);queue(now,2)
 for _,want:=range []string{"Аккаунтов с API FirstVDS: 1","Сроки FirstVDS (серверы API)","ID 123","ID 124","ID 125","сайтов: 1"}{if !strings.Contains(report(now),want){t.Fatalf("missing report text %q",want)}}
 if e=db.SaveFirstVDSRefresh(c,FirstVDSBilling{},now.Add(time.Hour),true);e!=nil{t.Fatal(e)}
 got,e:=db.FirstVDSBilling(aid);if e!=nil||len(got.Services)!=3||got.LastError==""||got.CheckedAt!=now.Format(time.RFC3339){t.Fatalf("failed refresh lost data: %+v %v",got,e)}
 queue(now.Add(time.Hour),2)
 if !strings.Contains(report(now.Add(time.Hour)),"Ошибка синхронизации FirstVDS"){t.Fatal("missing error")}
 if e=db.SaveFirstVDSRefresh(c,b,now.Add(24*time.Hour),false);e!=nil{t.Fatal(e)}
 queue(now.Add(24*time.Hour),2)
 queue(now.Add(72*time.Hour),2)
 if !strings.Contains(report(now.Add(72*time.Hour)),"Данные API устарели"){t.Fatal("missing stale warning")}
 if e=db.ConnectVerifiedFirstVDS(a,"new-cipher",b,now.Add(72*time.Hour));e!=nil{t.Fatal(e)}
 if e=db.SaveFirstVDSRefresh(c,b,now.Add(73*time.Hour),false);!errors.Is(e,sql.ErrNoRows){t.Fatalf("stale credentials: %v",e)}
 if e=db.DisconnectVerifiedFirstVDS(a);e!=nil{t.Fatal(e)}
 links,e:=db.FirstVDSLinks(aid);if e!=nil||len(links)!=2||links[0].Found||links[1].Found{t.Fatalf("mapping lost: %+v %v",links,e)}
 changed:=a;changed.Login="new"
 if e=db.UpdateHostingAccount(changed);!errors.Is(e,ErrHostingIdentityLocked){t.Fatalf("identity guard: %v",e)}
 bindings,e:=db.HostingForMonitor(mid);if e!=nil||len(bindings)!=1||bindings[0].Service.ManualExpiry!="2027-03-01"{t.Fatalf("manual fallback lost: %+v %v",bindings,e)}
}
