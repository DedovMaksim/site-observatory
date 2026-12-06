package hosting

import (
 "context"
 "io"
 "net/http"
 "strings"
 "testing"
)

type regruTestTransport func(*http.Request)(*http.Response,error)
func(f regruTestTransport) RoundTrip(req *http.Request)(*http.Response,error){return f(req)}

func regruMock(t *testing.T, balance, services string)*Regru{
 t.Helper()
 r:=NewRegru()
 r.client.Transport=regruTestTransport(func(req *http.Request)(*http.Response,error){
  if req.Method!="POST"||req.URL.Scheme!="https"||req.URL.Host!="api.reg.ru"||req.URL.RawQuery!=""{t.Fatal("unexpected request destination")}
  if err:=req.ParseForm();err!=nil{t.Fatal("invalid request form")}
  if req.PostForm.Get("username")!="test"||req.PostForm.Get("password")!="p&+%test"||req.PostForm.Get("input_format")!="plain"||req.PostForm.Get("output_format")!="json"{t.Fatal("incorrect request form")}
  var body string
  switch req.URL.Path{
  case "/api/regru2/user/get_balance":body=balance
  case "/api/regru2/service/get_list":body=services
  default:t.Fatal("unexpected API method")
  }
  return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(body)),Header:make(http.Header)},nil
 })
 return r
}

const regruZeroBalance=`{"answer":{"currency":"RUR","prepay":"0.00"},"charset":"utf-8","messagestore":null,"result":"success"}`
const regruEmptyServices=`{"answer":{"services":[]},"charset":"utf-8","messagestore":null,"result":"success"}`

func TestRegruEmptyAccount(t *testing.T){
 r:=regruMock(t,regruZeroBalance,regruEmptyServices)
 a,e:=r.Account(context.Background(),"test","p&+%test")
 if e!=nil||a.Balance.Balance!=0||a.Balance.Currency!="RUR"||a.Services==nil||len(a.Services)!=0{t.Fatalf("unexpected empty account: %+v %v",a,e)}
}

func TestRegruHostingServices(t *testing.T){
 // Synthetic fixture based on public API client field names; not a live hosting response.
 r:=regruMock(t,regruZeroBalance,`{"result":"success","answer":{"services":[{"service_id":123,"dname":"example.com","servtype":"srv_hosting_ispmgr","subtype":"Host-A","state":"A","expiration_date":"2027-01-15"},{"service_id":"124","servtype":"srv_hosting_ispmgr","state":"S","expiration_date":""},{"service_id":125,"servtype":"domain","expiration_date":"2027-02-01"},{"service_id":126,"servtype":"srv_certificate"}]}}`)
 a,e:=r.Account(context.Background(),"test","p&+%test")
 if e!=nil||len(a.Services)!=2{t.Fatalf("unexpected services: %+v %v",a,e)}
 if a.Services[0].ID!="123"||a.Services[0].Domain!="example.com"||a.Services[0].ExpirationDate!="2027-01-15"||a.Services[0].Subtype!="Host-A"||a.Services[0].State!="A"{t.Fatal("hosting fields lost")}
 if a.Services[1].ID!="124"||a.Services[1].ExpirationDate!=""||a.Services[1].State!="S"{t.Fatal("unknown date not preserved")}
}

func TestRegruRejectsInvalidResponses(t *testing.T){
 for _,tc:=range []struct{name,balance,services,want string}{
  {"ip",`{"result":"error","error_code":"ACCESS_DENIED_FROM_IP","error_text":"secret"}`,regruEmptyServices,"access denied from IP"},
  {"auth",`{"result":"error","error_code":"NO_AUTH"}`,regruEmptyServices,"authorization rejected"},
  {"balance",`{"result":"success","answer":{"currency":"RUR","prepay":"NaN"}}`,regruEmptyServices,"invalid REG.RU balance fields"},
  {"missing",regruZeroBalance,`{"result":"success","answer":{}}`,"invalid REG.RU services response"},
  {"null",regruZeroBalance,`{"result":"success","answer":{"services":null}}`,"invalid REG.RU services response"},
  {"date",regruZeroBalance,`{"result":"success","answer":{"services":[{"service_id":1,"servtype":"srv_hosting_ispmgr","expiration_date":"bad"}]}}`,"invalid REG.RU expiration date"},
  {"duplicate",regruZeroBalance,`{"result":"success","answer":{"services":[{"service_id":1,"servtype":"srv_hosting_ispmgr"},{"service_id":"1","servtype":"srv_hosting_ispmgr"}]}}`,"duplicate REG.RU service ID"},
 }{
  t.Run(tc.name,func(t *testing.T){
   r:=regruMock(t,tc.balance,tc.services)
   a,e:=r.Account(context.Background(),"test","p&+%test")
   if e==nil||!strings.Contains(e.Error(),tc.want)||strings.Contains(e.Error(),"secret"){t.Fatalf("unexpected error: %v",e)}
   if a.Services!=nil||a.Balance.Currency!=""{t.Fatal("partial snapshot returned")}
  })
 }
}

func TestRegruReadOnlyMethods(t *testing.T){
 r:=NewRegru()
 r.client.Transport=regruTestTransport(func(*http.Request)(*http.Response,error){t.Fatal("unexpected network call");return nil,nil})
 if _,e:=r.call(context.Background(),"service/renew","test","test");e==nil{t.Fatal("mutation allowed")}
 if _,e:=r.Balance(context.Background(),"","");e==nil{t.Fatal("missing credentials allowed")}
}
