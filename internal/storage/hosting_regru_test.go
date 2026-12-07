package storage

import (
 "database/sql"
 "errors"
 "path/filepath"
 "testing"
 "time"

 "example.com/site-observatory/internal/hosting"
)

func TestRegruStorage(t *testing.T){
 dir:=t.TempDir()
 path:=filepath.Join(dir,"observatory.db")
 db,e:=Open(path);if e!=nil{t.Fatal(e)}
 defer func(){db.Close()}()
 now:=time.Date(2026,12,6,9,0,0,0,time.UTC)
 id,e:=db.CreateHostingAccount(HostingAccount{Provider:"reg.ru",Name:"REG.RU test",Login:"test"});if e!=nil{t.Fatal(e)}
 a,e:=db.HostingAccountByID(id);if e!=nil{t.Fatal(e)}
 other,e:=db.CreateHostingAccount(HostingAccount{Provider:"beget",Name:"Beget",Login:"other"});if e!=nil{t.Fatal(e)}
 if e=db.ConnectHostingBilling(other,"beget-cipher","Blog",123,20,now);e!=nil{t.Fatal(e)}
 sid,e:=db.CreateHostingService(HostingService{AccountID:id,Name:"Manual",Kind:"shared",ManualExpiry:"2027-01-20"});if e!=nil{t.Fatal(e)}
 mid,e:=db.CreateMonitor("test","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 if e=db.LinkMonitorHosting(mid,sid);e!=nil{t.Fatal(e)}
 vault,e:=hosting.OpenVault(dir);if e!=nil{t.Fatal(e)}
 cipher,e:=vault.Seal(id,"test-secret");if e!=nil{t.Fatal(e)}
 if cipher=="test-secret"{t.Fatal("plaintext credential")}
 b:=RegruBilling{HostingBilling:HostingBilling{Balance:0},Currency:"RUR",Services:[]RegruService{}}
 if e=db.ConnectVerifiedRegru(a,cipher,b,now);e!=nil{t.Fatal(e)}
 got,e:=db.RegruBilling(id);if e!=nil||!got.Connected||got.Currency!="RUR"||got.Balance!=0||got.Services==nil||len(got.Services)!=0{t.Fatalf("empty account: %+v %v",got,e)}
 c,e:=db.RegruCredential(id);if e!=nil{t.Fatal(e)}
 plain,e:=vault.Unseal(id,c.Ciphertext);if e!=nil||plain!="test-secret"{t.Fatal("credential round trip failed")}
 if _,e=vault.Unseal(other,c.Ciphertext);e==nil{t.Fatal("cross-account decryption accepted")}
 if _,e=db.RegruCredential(other);!errors.Is(e,sql.ErrNoRows){t.Fatal("cross-provider credential accepted")}
 wrong:=a;wrong.ID=other
 if e=db.ConnectVerifiedRegru(wrong,cipher,b,now);!errors.Is(e,sql.ErrNoRows){t.Fatal("cross-provider write accepted")}
 wrong=a;wrong.Login="changed"
 if e=db.ConnectVerifiedRegru(wrong,cipher,b,now);!errors.Is(e,sql.ErrNoRows){t.Fatal("stale login accepted")}
 ids,e:=db.DueRegruAccounts(now.Add(23*time.Hour));if e!=nil||len(ids)!=0{t.Fatalf("early refresh: %v %v",ids,e)}
 ids,e=db.DueRegruAccounts(now.Add(24*time.Hour));if e!=nil||len(ids)!=1||ids[0]!=id{t.Fatalf("due accounts: %v %v",ids,e)}
 b.Balance=250
 b.Services=[]RegruService{{RemoteID:"123",Type:"srv_hosting_ispmgr",Domain:"example.com",ExpirationDate:"2027-01-15"},{RemoteID:"124",Type:"srv_hosting_ispmgr"}}
 if e=db.SaveRegruRefresh(c,b,now.Add(time.Hour),false);e!=nil{t.Fatal(e)}
 if e=db.SaveRegruRefresh(c,RegruBilling{},now.Add(2*time.Hour),true);e!=nil{t.Fatal(e)}
 got,e=db.RegruBilling(id);if e!=nil||got.Balance!=250||len(got.Services)!=2||got.Services[0].ExpirationDate!="2027-01-15"||got.Services[1].ExpirationDate!=""||got.LastError==""||got.CheckedAt!=now.Add(time.Hour).Format(time.RFC3339){t.Fatalf("last good snapshot: %+v %v",got,e)}
 bad:=b;bad.Services=append(append([]RegruService{},b.Services...),b.Services[0])
 if e=db.SaveRegruRefresh(c,bad,now,false);e==nil{t.Fatal("duplicate service accepted")}
 next,e:=vault.Seal(id,"replacement");if e!=nil{t.Fatal(e)}
 if e=db.ConnectVerifiedRegru(a,next,b,now.Add(3*time.Hour));e!=nil{t.Fatal(e)}
 if e=db.SaveRegruRefresh(c,b,now.Add(4*time.Hour),false);!errors.Is(e,sql.ErrNoRows){t.Fatal("stale credential refresh accepted")}
 if e=db.Close();e!=nil{t.Fatal(e)}
 db,e=Open(path);if e!=nil{t.Fatal(e)}
 got,e=db.RegruBilling(id);if e!=nil||len(got.Services)!=2||got.LastError!=""{t.Fatalf("reopened snapshot: %+v %v",got,e)}
 if e=db.DisconnectHostingBilling(id);e!=nil{t.Fatal(e)}
 for _,table:=range []string{"hosting_regru_details","hosting_regru_services"}{
  var count int
  if e=db.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE account_id=?",id).Scan(&count);e!=nil||count!=0{t.Fatalf("cascade %s: %d %v",table,count,e)}
 }
 bindings,e:=db.HostingForMonitor(mid);if e!=nil||len(bindings)!=1||bindings[0].Service.ManualExpiry!="2027-01-20"{t.Fatalf("manual binding changed: %+v %v",bindings,e)}
 old,e:=db.HostingBilling(other);if e!=nil||old.Balance!=123{t.Fatalf("other provider changed: %+v %v",old,e)}
}

func TestRegruServiceLinks(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"observatory.db"));if e!=nil{t.Fatal(e)}
 defer db.Close()
 now:=time.Date(2026,12,6,9,0,0,0,time.UTC)
 aid,e:=db.CreateHostingAccount(HostingAccount{Provider:"reg.ru",Name:"REG.RU",Login:"test"});if e!=nil{t.Fatal(e)}
 a,e:=db.HostingAccountByID(aid);if e!=nil{t.Fatal(e)}
 other,e:=db.CreateHostingAccount(HostingAccount{Provider:"reg.ru",Name:"Other",Login:"other"});if e!=nil{t.Fatal(e)}
 makeService:=func(account int64,kind string)int64{
  id,err:=db.CreateHostingService(HostingService{AccountID:account,Name:"test",Kind:kind,ManualExpiry:"2027-01-20"});if err!=nil{t.Fatal(err)}
  return id
 }
 sid,sid2,vps,foreign:=makeService(aid,"shared"),makeService(aid,"shared"),makeService(aid,"vps"),makeService(other,"shared")
 b:=RegruBilling{Currency:"RUR",Services:[]RegruService{{RemoteID:"123",Type:"srv_hosting_ispmgr",ExpirationDate:"2027-01-15"}}}
 if e=db.SetRegruLink(aid,sid,"123",now);!errors.Is(e,ErrRegruSnapshotStale){t.Fatalf("unconnected: %v",e)}
 if e=db.ConnectVerifiedRegru(a,"cipher",b,now);e!=nil{t.Fatal(e)}
 for _,id:=range []int64{vps,foreign}{if e=db.SetRegruLink(aid,id,"123",now);!errors.Is(e,sql.ErrNoRows){t.Fatalf("wrong service: %v",e)}}
 if e=db.SetRegruLink(aid,sid,"999",now);!errors.Is(e,sql.ErrNoRows){t.Fatalf("unknown remote: %v",e)}
 if e=db.SetRegruLink(aid,sid,"123",now.Add(37*time.Hour));!errors.Is(e,ErrRegruSnapshotStale){t.Fatalf("stale: %v",e)}
 if e=db.SetRegruLink(aid,sid,"123",now);e!=nil{t.Fatal(e)}
 if e=db.SetRegruLink(aid,sid2,"123",now);!errors.Is(e,ErrRegruAlreadyLinked){t.Fatalf("duplicate: %v",e)}
 if e=db.UpdateHostingService(HostingService{ID:sid,AccountID:aid,Name:"test",Kind:"vps"});e==nil{t.Fatal("mapped service type changed")}
 links,e:=db.RegruLinks(aid);if e!=nil||len(links)!=1||!links[0].Found||links[0].Remote.ExpirationDate!="2027-01-15"{t.Fatalf("link: %+v %v",links,e)}
 c,e:=db.RegruCredential(aid);if e!=nil{t.Fatal(e)}
 b.Services=[]RegruService{}
 if e=db.SaveRegruRefresh(c,b,now.Add(time.Hour),false);e!=nil{t.Fatal(e)}
 links,e=db.RegruLinks(aid);if e!=nil||len(links)!=1||links[0].Found{t.Fatalf("missing remote: %+v %v",links,e)}
 if e=db.DisconnectVerifiedRegru(a);e!=nil{t.Fatal(e)}
 links,e=db.RegruLinks(aid);if e!=nil||len(links)!=1||links[0].RemoteID!="123"{t.Fatalf("disconnect removed mapping: %+v %v",links,e)}
 changed:=a;changed.Login="changed"
 if e=db.UpdateHostingAccount(changed);!errors.Is(e,ErrHostingIdentityLocked){t.Fatalf("identity changed: %v",e)}
 if e=db.DeleteRegruLink(other,sid);!errors.Is(e,sql.ErrNoRows){t.Fatalf("foreign unlink: %v",e)}
 if e=db.DeleteRegruLink(aid,sid);e!=nil{t.Fatal(e)}
 if e=db.UpdateHostingAccount(changed);e!=nil{t.Fatal(e)}
 var date string
 if e=db.QueryRow("SELECT manual_expiry FROM hosting_services WHERE id=?",sid).Scan(&date);e!=nil||date!="2027-01-20"{t.Fatalf("manual date changed: %s %v",date,e)}
}

func TestImportRegruService(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"import.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 now:=time.Now()
 aid,e:=db.CreateHostingAccount(HostingAccount{Provider:"reg.ru",Name:"Test",Login:"test"});if e!=nil{t.Fatal(e)}
 a,e:=db.HostingAccountByID(aid);if e!=nil{t.Fatal(e)}
 b:=RegruBilling{Currency:"RUR",Services:[]RegruService{{RemoteID:"123",Type:"srv_hosting_ispmgr",Subtype:"Host-0-0420",ExpirationDate:"2028-07-06"},{RemoteID:"124",Type:"srv_hosting_ispmgr"}}}
 if _,e=db.ImportRegruService(aid,"123",now);!errors.Is(e,ErrRegruSnapshotStale){t.Fatalf("unconnected: %v",e)}
 if e=db.ConnectVerifiedRegru(a,"cipher",b,now);e!=nil{t.Fatal(e)}
 if _,e=db.ImportRegruService(aid,"123",now.Add(37*time.Hour));!errors.Is(e,ErrRegruSnapshotStale){t.Fatalf("stale: %v",e)}
 if _,e=db.ImportRegruService(aid,"999",now);!errors.Is(e,sql.ErrNoRows){t.Fatalf("unknown remote: %v",e)}
 sid,e:=db.ImportRegruService(aid,"123",now);if e!=nil{t.Fatal(e)}
 links,e:=db.RegruLinks(aid);if e!=nil||len(links)!=1||links[0].ServiceID!=sid||!links[0].Found{t.Fatalf("mapping: %+v %v",links,e)}
 if _,e=db.ImportRegruService(aid,"123",now);!errors.Is(e,ErrRegruAlreadyLinked){t.Fatalf("duplicate: %v",e)}
 manual,e:=db.CreateHostingService(HostingService{AccountID:aid,Name:"Manual",Kind:"shared",ManualExpiry:"2027-01-15"});if e!=nil{t.Fatal(e)}
 if _,e=db.ImportRegruService(aid,"124",now);!errors.Is(e,ErrRegruUnmappedLocal){t.Fatalf("duplicate local guard: %v",e)}
 if e=db.SetRegruLink(aid,manual,"124",now);e!=nil{t.Fatal(e)}
 var n int
 if e=db.QueryRow("SELECT COUNT(*) FROM hosting_services WHERE account_id=?",aid).Scan(&n);e!=nil||n!=2{t.Fatalf("services %d %v",n,e)}
}
