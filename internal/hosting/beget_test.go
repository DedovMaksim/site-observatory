package hosting

import (
 "context"
 "io"
 "net/http"
 "strings"
 "testing"
)
type roundTripFunc func(*http.Request)(*http.Response,error)
func (f roundTripFunc) RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestBegetAccount(t *testing.T){
 for _,tc:=range []struct{body string;ok bool}{
 {`{"status":"success","answer":{"status":"success","result":{"plan_name":"Blog","user_balance":"12.50","user_days_to_block":0}}}`,true},
 {`{"status":"success","answer":{"status":"success","result":{"user_balance":10}}}`,false},
 {`{"status":"success","answer":{"status":"error","errors":[{"error_text":"secret"}]}}`,false},
 }{
 b:=NewBeget()
 b.client.Transport=roundTripFunc(func(r *http.Request)(*http.Response,error){
 if r.Method!="POST"||r.URL.String()!="https://api.beget.com/api/user/getAccountInfo"{t.Fatal("unexpected request")}
 if e:=r.ParseForm();e!=nil||r.PostForm.Get("passwd")!="secret"{t.Fatal("missing form")}
 return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(tc.body)),Header:make(http.Header)},nil
 })
 v,e:=b.Account(context.Background(),"login","secret")
 if (e==nil)!=tc.ok{t.Fatalf("unexpected result %v",e)}
 if e!=nil&&strings.Contains(e.Error(),"secret"){t.Fatal("secret leaked")}
 if tc.ok&&(v.Balance!=12.5||v.DaysToBlock!=0||v.Plan!="Blog"){t.Fatalf("%+v",v)}
 }
}
func TestVault(t *testing.T){
 dir:=t.TempDir();v,e:=OpenVault(dir);if e!=nil{t.Fatal(e)}
 a,e:=v.Seal(1,"secret");if e!=nil{t.Fatal(e)}
 b,e:=v.Seal(1,"secret");if e!=nil||a==b||strings.Contains(a,"secret"){t.Fatal("unsafe encryption")}
 v,e=OpenVault(dir);if e!=nil{t.Fatal(e)}
 s,e:=v.Unseal(1,a);if e!=nil||s!="secret"{t.Fatal("decrypt failed")}
 if _,e=v.Unseal(2,a);e==nil{t.Fatal("cross-account decryption")}
}
