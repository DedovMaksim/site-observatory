package hosting

import (
 "context"
 "encoding/json"
 "io"
 "net/http"
 "strings"
 "testing"
)
func TestSpaceWebAccount(t *testing.T){
 for _,tc:=range []struct{body string;ok bool}{
 {`{"jsonrpc":"2.0","id":1,"result":{"balance":{"real_balance":0,"bonus_balance":0},"status":"test","blockInfo":{"days_date":"17.12.2026","days":14},"edgeDate":"2026-12-03"}}`,true},
 {`{"jsonrpc":"2.0","id":1,"error":{"code":-32400,"message":"secret"}}`,false},
 {`{"jsonrpc":"2.0","id":1,"result":{"balance":{"real_balance":0},"status":"test","blockInfo":{"days_date":"17.12.2026"}}}`,false},
 {`{"jsonrpc":"2.0","id":1,"result":null}`,false},
 }{
 s:=NewSpaceWeb()
 s.client.Transport=roundTripFunc(func(r *http.Request)(*http.Response,error){
 if r.Method!="POST"||r.URL.String()!="https://api.sweb.ru/pay/"||r.Header.Get("Authorization")!="Bearer secret"{t.Fatal("unexpected request")}
 var p struct{Method string;Params map[string]any}
 if json.NewDecoder(r.Body).Decode(&p)!=nil||p.Method!="index"||p.Params==nil{t.Fatal("invalid request body")}
 return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(tc.body)),Header:make(http.Header)},nil
 })
 info,e:=s.Account(context.Background(),"secret")
 if (e==nil)!=tc.ok{t.Fatalf("unexpected result: %v",e)}
 if e!=nil&&strings.Contains(e.Error(),"secret"){t.Fatal("secret leaked")}
 if tc.ok&&(info.Balance!=0||info.BonusBalance==nil||*info.BonusBalance!=0||info.Status!="test"||info.DaysToBlock!=14||info.BlockDate!="2026-12-17"){t.Fatalf("%+v",info)}
 }
}
func TestSpaceWebTechnicalDomains(t *testing.T){
 s:=NewSpaceWeb()
 s.client.Transport=roundTripFunc(func(r *http.Request)(*http.Response,error){
 if r.URL.String()!="https://api.sweb.ru/sites"{t.Fatal("unexpected endpoint")}
 return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":[{"id":null,"domainTech":"Demo.temp.swtest.ru"},{"id":1,"domainTech":"demo.temp.swtest.ru."},{"id":2,"domainTech":""}]}`)),Header:make(http.Header)},nil
 })
 names,e:=s.TechnicalDomains(context.Background(),"secret")
 if e!=nil||len(names)!=1||names[0]!="demo.temp.swtest.ru"{t.Fatalf("%v %v",names,e)}
}

func TestSpaceWebVariableBilling(t *testing.T){
 for _,tc:=range []struct{name,body,date string;days int}{
  {"selena-live-shape",`{"balance":{"real_balance":42.0,"bonus_balance":0},"status":"","blockInfo":[]}`,"",0},
  {"empty-array",`{"balance":{"real_balance":42,"bonus_balance":0},"status":"active","blockInfo":[]}`,"",0},
  {"unknown-array",`{"balance":{"real_balance":42,"bonus_balance":0},"status":"active","blockInfo":[{"reason":"unknown"}]}`,"",0},
  {"null",`{"balance":{"real_balance":42,"bonus_balance":0},"status":"active","blockInfo":null}`,"",0},
  {"singleton",`{"balance":{"real_balance":42,"bonus_balance":0},"status":"active","blockInfo":[{"days_date":"24.12.2026","days":0}]}`,"2026-12-24",0},
  {"documented-envelope",`[{"balance":{"real_balance":42,"bonus_balance":0},"status":"active","blockInfo":{"days_date":"25.12.2026","days":1}}]`,"2026-12-25",1},
 }{
  t.Run(tc.name,func(t *testing.T){
   s:=NewSpaceWeb()
   s.client.Transport=roundTripFunc(func(r *http.Request)(*http.Response,error){
    return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":`+tc.body+`}`)),Header:make(http.Header)},nil
   })
   info,e:=s.Account(context.Background(),"secret")
   wantStatus:="active";if tc.name=="selena-live-shape"{wantStatus=""}
   if e!=nil||info.Balance!=42||info.BonusBalance==nil||*info.BonusBalance!=0||info.Status!=wantStatus||info.BlockDate!=tc.date||info.DaysToBlock!=tc.days{t.Fatalf("unexpected snapshot: %+v %v",info,e)}
  })
 }
}
