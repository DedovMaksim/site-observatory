package hostingwatch

import (
 "context"
 "errors"
 "path/filepath"
 "testing"
 "time"

 "example.com/site-observatory/internal/hosting"
 "example.com/site-observatory/internal/storage"
)

type fakeRegru struct {
 calls int
 info hosting.RegruInfo
 err error
}
func(f *fakeRegru) Account(ctx context.Context,login,password string)(hosting.RegruInfo,error){
 f.calls++
 if login!="test"||password!="secret"{return hosting.RegruInfo{},errors.New("unexpected credentials")}
 return f.info,f.err
}

func TestRegruScheduledRefresh(t *testing.T){
 dir:=t.TempDir()
 db,e:=storage.Open(filepath.Join(dir,"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 r,e:=New(db,dir);if e!=nil{t.Fatal(e)}
 f:=&fakeRegru{info:hosting.RegruInfo{Balance:hosting.RegruBalance{Currency:"RUR"},Services:[]hosting.RegruService{}}}
 r.regru=f
 id,e:=db.CreateHostingAccount(storage.HostingAccount{Provider:"reg.ru",Name:"Test",Login:"test"});if e!=nil{t.Fatal(e)}
 a,e:=db.HostingAccountByID(id);if e!=nil{t.Fatal(e)}
 ctx:=context.Background()
 if e=r.ConnectRegru(ctx,a,"secret");e!=nil{t.Fatal(e)}
 now:=time.Now()
 r.refreshDueRegru(ctx,now)
 if f.calls!=1{t.Fatalf("early refresh: %d",f.calls)}
 if _,e=db.Exec("UPDATE hosting_billing SET attempted_at=? WHERE account_id=?",now.Add(-25*time.Hour).UTC().Format(time.RFC3339),id);e!=nil{t.Fatal(e)}
 f.info.Balance.Balance=120
 f.info.Services=[]hosting.RegruService{{ID:"123",Type:"srv_hosting_ispmgr",ExpirationDate:"2027-01-15"}}
 r.refreshDueRegru(ctx,now)
 r.refreshDueRegru(ctx,now)
 if f.calls!=2{t.Fatalf("duplicate refresh: %d",f.calls)}
 got,e:=db.RegruBilling(id);if e!=nil||got.Balance!=120||len(got.Services)!=1{t.Fatalf("snapshot: %+v %v",got,e)}
 if _,e=db.Exec("UPDATE hosting_billing SET attempted_at=? WHERE account_id=?",now.Add(-25*time.Hour).UTC().Format(time.RFC3339),id);e!=nil{t.Fatal(e)}
 f.err=errors.New("test failure")
 r.refreshDueRegru(ctx,now)
 r.refreshDueRegru(ctx,now)
 if f.calls!=3{t.Fatalf("failure retry too early: %d",f.calls)}
 got,e=db.RegruBilling(id);if e!=nil||got.Balance!=120||len(got.Services)!=1||got.LastError==""{t.Fatalf("failed refresh lost snapshot: %+v %v",got,e)}
 cancelled,cancel:=context.WithCancel(ctx);cancel()
 r.refreshDueRegru(cancelled,now.Add(48*time.Hour))
 if f.calls!=3{t.Fatal("cancelled refresh ran")}
}
