package hostingwatch

import (
 "os"
 "path/filepath"
 "testing"
 "time"
 "example.com/site-observatory/internal/storage"
)

func TestMissingVaultKeyDoesNotRegenerate(t *testing.T){
 dir:=t.TempDir()
 db,e:=storage.Open(filepath.Join(dir,"observatory.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 if _,e=New(db,dir);e!=nil{t.Fatal(e)}
 id,e:=db.CreateHostingAccount(storage.HostingAccount{Provider:"beget",Name:"client",Login:"client"});if e!=nil{t.Fatal(e)}
 if e=db.ConnectHostingBilling(id,"cipher","Blog",12,7,time.Now());e!=nil{t.Fatal(e)}
 key:=filepath.Join(dir,"hosting.key")
 if e=os.Remove(key);e!=nil{t.Fatal(e)}
 if _,e=New(db,dir);e==nil{t.Fatal("missing key accepted")}
 if _,e=os.Stat(key);!os.IsNotExist(e){t.Fatal("key silently regenerated")}
}
