package hosting

import (
 "context"
 "io"
 "net/http"
 "strings"
 "testing"
)
func TestTimewebAPIContract(t *testing.T){
 c:=NewTimeweb()
 calls:=0
 c.client.Transport=roundTripFunc(func(r *http.Request)(*http.Response,error){
  calls++
  if r.URL.Scheme!="https"||r.URL.Host!="api.timeweb.ru"||r.Header.Get("X-App-Key")!="sample-key"{t.Fatal("unexpected endpoint or key")}
  var body string
  switch r.URL.Path{
  case "/v1.2/access":
   login,password,ok:=r.BasicAuth()
   if !ok||login!="demo"||password!="sample-password"||r.Method!="POST"{t.Fatal("incorrect auth request")}
   body=`{"token":"sample-token","mysql_password":"ignored-secret"}`
  case "/v1.1/accounts/demo/status":
   if r.Method!="GET"||r.Header.Get("Authorization")!="Bearer sample-token"{t.Fatal("incorrect status request")}
   body=`{"days_left":16.61,"blocked":false,"plan_expires_date":"2027-01-20T15:28:33Z","plan_id":20,"mysql_password":"ignored-secret"}`
  case "/v1.1/finances/accounts/demo":
   if r.Method!="GET"||r.Header.Get("Authorization")!="Bearer sample-token"{t.Fatal("incorrect finance request")}
   body=`{"balance":0,"available_balance":54.459,"monthly_fee":100,"currency":"RUB"}`
  default:t.Fatal("unexpected path")
  }
  return &http.Response{StatusCode:200,Header:make(http.Header),Body:io.NopCloser(strings.NewReader(body))},nil
 })
 ctx:=context.Background()
 token,e:=c.GetToken(ctx,"demo","sample-password","sample-key")
 if e!=nil||token!="sample-token"{t.Fatal("token failed",e)}
 info,e:=c.Account(ctx,"demo","sample-key",token)
 if e!=nil||info.Balance!=0||info.AvailableBalance!=54.459||info.MonthlyFee!=100||info.DaysLeft!=16.61||info.Blocked||info.PlanID!=20||info.PlanExpiresDate!="2027-01-20"||calls!=3{t.Fatalf("invalid result %+v %v",info,e)}
}
func TestTimewebSafeFailures(t *testing.T){
 for _,tc:=range []struct{name string;status int;body string}{
  {"unauthorized",401,`{"error":"private-secret"}`},
  {"forbidden",403,`{"error":"private-secret"}`},
  {"rate-limit",429,`{}`},
  {"redirect",302,`{}`},
  {"server-error",500,`{}`},
  {"malformed",200,`private-secret`},
  {"missing-fields",200,`{}`},
  {"oversized",200,strings.Repeat("x",2*1024*1024+1)},
 }{
  t.Run(tc.name,func(t *testing.T){
   c:=NewTimeweb()
   calls:=0
   c.client.Transport=roundTripFunc(func(r *http.Request)(*http.Response,error){
    calls++
    h:=make(http.Header);h.Set("Location","https://example.org/")
    return &http.Response{StatusCode:tc.status,Header:h,Body:io.NopCloser(strings.NewReader(tc.body))},nil
   })
   _,e:=c.Account(context.Background(),"demo","sample-key","sample-token")
   if e==nil||strings.Contains(e.Error(),"private-secret")||strings.Contains(e.Error(),"sample-token"){t.Fatal("unsafe or missing error")}
   if tc.status!=200&&calls!=1{t.Fatal("unexpected follow-up request")}
  })
 }
}
