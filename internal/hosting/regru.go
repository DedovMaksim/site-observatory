package hosting

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/url"
 "strconv"
 "strings"
 "time"
)

// Regru implements read-only REG.API 2.0 calls. No renewal or purchase methods.
type Regru struct { client *http.Client }
type RegruBalance struct { Balance float64; Currency string }
type RegruService struct {
 ID string
 Domain string
 Type string
 Subtype string
 State string
 ExpirationDate string // ISO date; empty means unknown.
}
type RegruInfo struct { Balance RegruBalance; Services []RegruService }

func NewRegru() *Regru {
 return &Regru{client:&http.Client{Timeout:15*time.Second,Transport:&http.Transport{Proxy:nil},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}}
}

func(r *Regru) call(ctx context.Context,method,login,password string)(json.RawMessage,error){
 if strings.TrimSpace(login)==""||len(login)>150||password==""||len(password)>1024{return nil,errors.New("invalid REG.RU credentials")}
 if method!="user/get_balance"&&method!="service/get_list"{return nil,errors.New("unsupported REG.RU method")}
 form:=url.Values{"username":{login},"password":{password},"input_format":{"plain"},"output_format":{"json"}}
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,"https://api.reg.ru/api/regru2/"+method,strings.NewReader(form.Encode()))
 if err!=nil{return nil,errors.New("cannot create REG.RU request")}
 req.Header.Set("Content-Type","application/x-www-form-urlencoded")
 req.Header.Set("Accept","application/json")
 resp,err:=r.client.Do(req)
 if err!=nil{return nil,errors.New("REG.RU connection failed")}
 defer resp.Body.Close()
 if resp.StatusCode!=http.StatusOK{return nil,errors.New("REG.RU HTTP error")}
 data,err:=io.ReadAll(io.LimitReader(resp.Body,2*1024*1024+1))
 if err!=nil||len(data)>2*1024*1024{return nil,errors.New("REG.RU response too large or unreadable")}
 var envelope struct{
  Result string `json:"result"`
  ErrorCode string `json:"error_code"`
  Answer json.RawMessage `json:"answer"`
 }
 if json.Unmarshal(data,&envelope)!=nil{return nil,errors.New("invalid REG.RU response")}
 if envelope.Result!="success"{
  switch envelope.ErrorCode{
  case "ACCESS_DENIED_FROM_IP":return nil,errors.New("REG.RU access denied from IP")
  case "NO_AUTH","PASSWORD_AUTH_FAILED","AUTH_FAILED":return nil,errors.New("REG.RU authorization rejected")
  default:return nil,errors.New("REG.RU API rejected request")
  }
 }
 if len(envelope.Answer)==0||string(envelope.Answer)=="null"{return nil,errors.New("missing REG.RU answer")}
 return envelope.Answer,nil
}

func(r *Regru) Balance(ctx context.Context,login,password string)(RegruBalance,error){
 raw,err:=r.call(ctx,"user/get_balance",login,password)
 if err!=nil{return RegruBalance{},err}
 var v struct{Prepay json.RawMessage `json:"prepay"`; Currency string `json:"currency"`}
 if json.Unmarshal(raw,&v)!=nil{return RegruBalance{},errors.New("invalid REG.RU balance response")}
 balance,err:=number(v.Prepay)
 if err!=nil||strings.TrimSpace(v.Currency)==""{return RegruBalance{},errors.New("invalid REG.RU balance fields")}
 return RegruBalance{Balance:balance,Currency:v.Currency},nil
}

// Services returns ISPmanager hosting only. Domain registration, SSL and
// unrelated services must never become hosting expiry alerts.
func(r *Regru) Services(ctx context.Context,login,password string)([]RegruService,error){
 raw,err:=r.call(ctx,"service/get_list",login,password)
 if err!=nil{return nil,err}
 var v struct{Services []struct{
  ID json.RawMessage `json:"service_id"`
  Domain string `json:"dname"`
  Type string `json:"servtype"`
  Subtype string `json:"subtype"`
  State string `json:"state"`
  Expiration string `json:"expiration_date"`
 } `json:"services"`}
 if json.Unmarshal(raw,&v)!=nil||v.Services==nil{return nil,errors.New("invalid REG.RU services response")}
 out:=make([]RegruService,0)
 seen:=map[string]bool{}
 for _,s:=range v.Services{
  if s.Type!="srv_hosting_ispmgr"{continue}
  id:=string(s.ID)
  if len(id)>0&&id[0]=='"'{if json.Unmarshal(s.ID,&id)!=nil{return nil,errors.New("invalid REG.RU service ID")}}
  n,err:=strconv.ParseUint(id,10,64)
  if err!=nil||n==0{return nil,errors.New("invalid REG.RU service ID")}
  id=strconv.FormatUint(n,10)
  if seen[id]{return nil,errors.New("duplicate REG.RU service ID")}
  seen[id]=true
  expiration:=strings.TrimSpace(s.Expiration)
  if expiration!=""{if _,err:=time.Parse("2006-01-02",expiration);err!=nil{return nil,errors.New("invalid REG.RU expiration date")}}
  out=append(out,RegruService{ID:id,Domain:s.Domain,Type:s.Type,Subtype:s.Subtype,State:s.State,ExpirationDate:expiration})
 }
 return out,nil
}

// Account returns a complete snapshot or an error. Callers must preserve
// the previous successful snapshot if either request fails.
func(r *Regru) Account(ctx context.Context,login,password string)(RegruInfo,error){
 balance,err:=r.Balance(ctx,login,password)
 if err!=nil{return RegruInfo{},err}
 services,err:=r.Services(ctx,login,password)
 if err!=nil{return RegruInfo{},err}
 return RegruInfo{Balance:balance,Services:services},nil
}
