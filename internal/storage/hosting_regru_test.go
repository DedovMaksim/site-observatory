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
