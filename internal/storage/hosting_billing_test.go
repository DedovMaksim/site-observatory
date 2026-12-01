package storage
import("testing";"path/filepath";"time")
func TestHostingBillingPreservesLastGood(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 id,e:=db.CreateHostingAccount(HostingAccount{Provider:"beget",Name:"a",Login:"a"});if e!=nil{t.Fatal(e)}
 now:=time.Now()
 if e=db.ConnectHostingBilling(id,"cipher","Blog",123,14,now);e!=nil{t.Fatal(e)}
 c,e:=db.HostingCredential(id);if e!=nil{t.Fatal(e)}
 if e=db.SaveHostingRefresh(c,"",0,0,now.Add(time.Hour),true);e!=nil{t.Fatal(e)}
 b,e:=db.HostingBilling(id);if e!=nil||b.Balance!=123||b.Days!=14||b.LastError==""{t.Fatalf("%+v %v",b,e)}
 if e=db.ConnectHostingBilling(id,"newcipher","Blog",200,20,now);e!=nil{t.Fatal(e)}
 if e=db.SaveHostingRefresh(c,"old",0,0,now,false);e!=nil{t.Fatal(e)}
 b,e=db.HostingBilling(id);if e!=nil||b.Balance!=200{t.Fatalf("%+v %v",b,e)}
 if e=db.DisconnectHostingBilling(id);e!=nil{t.Fatal(e)}
 if _,e=db.HostingCredential(id);e==nil{t.Fatal("credential not removed")}
}
