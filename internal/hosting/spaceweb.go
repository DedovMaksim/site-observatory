package hosting

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "math"
 "net/http"
 "strings"
 "time"
)

// SpaceWeb uses bearer tokens for monitoring; passwords are used only for explicit token issuance.
type SpaceWeb struct{ client *http.Client }
type SpaceWebInfo struct {
 Balance float64
 BonusBalance *float64
 Status string
 BlockDate string
 DaysToBlock int
}

func NewSpaceWeb() *SpaceWeb {
 return &SpaceWeb{client:&http.Client{Timeout:10*time.Second,Transport:&http.Transport{Proxy:nil},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}}
}
func(s *SpaceWeb) call(ctx context.Context, endpoint,token string,params map[string]any)(json.RawMessage,error){
 if endpoint!="pay/"&&endpoint!="sites"{return nil,errors.New("unsupported SpaceWeb endpoint")}
 if !validSpaceWebToken(token){return nil,errors.New("invalid SpaceWeb token")}
 return s.rpc(ctx,endpoint,"index",token,params)
}
func validSpaceWebToken(token string)bool{
 return token!=""&&len(token)<=4096&&!strings.ContainsAny(token," \r\n\t")
}
// GetToken performs explicit, one-time authorization. Neither the credentials
// nor provider error bodies are returned or persisted.
func(s *SpaceWeb) GetToken(ctx context.Context,login,password string)(string,error){
 login=strings.TrimSpace(login)
 if login==""||len(login)>150||password==""||len(password)>1024{return "",errors.New("invalid SpaceWeb credentials")}
 raw,e:=s.rpc(ctx,"notAuthorized/","getToken","",map[string]any{"login":login,"password":password})
 if e!=nil{return "",e}
 var token string
 if json.Unmarshal(raw,&token)!=nil||!validSpaceWebToken(token){return "",errors.New("invalid SpaceWeb token response")}
 return token,nil
}
func(s *SpaceWeb) rpc(ctx context.Context,endpoint,method,token string,params map[string]any)(json.RawMessage,error){
 payload,e:=json.Marshal(map[string]any{"jsonrpc":"2.0","method":method,"params":params,"id":1})
 if e!=nil{return nil,errors.New("cannot encode SpaceWeb request")}
 req,e:=http.NewRequestWithContext(ctx,http.MethodPost,"https://api.sweb.ru/"+endpoint,bytes.NewReader(payload))
 if e!=nil{return nil,errors.New("cannot create SpaceWeb request")}
 if token!=""{req.Header.Set("Authorization","Bearer "+token)}
 req.Header.Set("Content-Type","application/json; charset=utf-8")
 req.Header.Set("Accept","application/json")
 resp,e:=s.client.Do(req)
 if e!=nil{return nil,errors.New("SpaceWeb connection failed")}
 defer resp.Body.Close()
 if resp.StatusCode==401||resp.StatusCode==403{return nil,errors.New("SpaceWeb authorization rejected")}
 if resp.StatusCode!=200{return nil,errors.New("SpaceWeb HTTP error")}
 data,e:=io.ReadAll(io.LimitReader(resp.Body,2*1024*1024+1))
 if e!=nil||len(data)>2*1024*1024{return nil,errors.New("SpaceWeb response too large or unreadable")}
 var envelope struct{
  Version string `json:"jsonrpc"`
  ID int `json:"id"`
  Error json.RawMessage `json:"error"`
  Result json.RawMessage `json:"result"`
 }
 if json.Unmarshal(data,&envelope)!=nil||envelope.Version!="2.0"||envelope.ID!=1{return nil,errors.New("invalid SpaceWeb response")}
 if len(envelope.Error)>0&&string(envelope.Error)!="null"{return nil,errors.New("SpaceWeb API rejected request")}
 if len(envelope.Result)==0||string(envelope.Result)=="null"{return nil,errors.New("missing SpaceWeb result")}
 return envelope.Result,nil
}
func(s *SpaceWeb) Account(ctx context.Context,token string)(SpaceWebInfo,error){
 raw,e:=s.call(ctx,"pay/",token,map[string]any{});if e!=nil{return SpaceWebInfo{},e}
 var v struct{
  Balance struct{Real json.RawMessage `json:"real_balance"`;Bonus json.RawMessage `json:"bonus_balance"`} `json:"balance"`
  Status string `json:"status"`
  Block json.RawMessage `json:"blockInfo"`
 }
 // The provider documents an array envelope but existing accounts return an object.
 raw=bytes.TrimSpace(raw)
 if len(raw)>0&&raw[0]=='['{
  var items []json.RawMessage
  if json.Unmarshal(raw,&items)!=nil||len(items)!=1{return SpaceWebInfo{},errors.New("invalid SpaceWeb billing response")}
  raw=items[0]
 }
 if json.Unmarshal(raw,&v)!=nil{return SpaceWebInfo{},errors.New("invalid SpaceWeb billing response")}
 balance,e:=number(v.Balance.Real)
 if e!=nil||strings.TrimSpace(v.Status)==""{return SpaceWebInfo{},errors.New("invalid SpaceWeb billing fields")}
 info:=SpaceWebInfo{Balance:balance,Status:v.Status}
 info.BlockDate,info.DaysToBlock,e=spaceWebDeadline(v.Block)
 if e!=nil{return SpaceWebInfo{},e}
 if len(v.Balance.Bonus)>0&&string(v.Balance.Bonus)!="null"{b,e:=number(v.Balance.Bonus);if e!=nil{return SpaceWebInfo{},errors.New("invalid SpaceWeb bonus balance")};info.BonusBalance=&b}
 return info,nil
}

// An empty or unfamiliar array is not a forecast. Never infer zero days
// from it; a singleton object with explicit valid fields is unambiguous.
func spaceWebDeadline(raw json.RawMessage)(string,int,error){
 raw=bytes.TrimSpace(raw)
 if len(raw)==0||bytes.Equal(raw,[]byte("null")){return "",0,nil}
 if raw[0]=='['{
  var items []json.RawMessage
  if json.Unmarshal(raw,&items)!=nil{return "",0,errors.New("invalid SpaceWeb billing fields")}
  if len(items)!=1{return "",0,nil}
  item:=bytes.TrimSpace(items[0])
  if len(item)==0||item[0]!='{'{return "",0,nil}
  var fields map[string]json.RawMessage
  if json.Unmarshal(item,&fields)!=nil||fields["days_date"]==nil||fields["days"]==nil{return "",0,nil}
  raw=item
 }
 var b struct{Date string `json:"days_date"`;Days json.RawMessage `json:"days"`}
 if json.Unmarshal(raw,&b)!=nil{return "",0,errors.New("invalid SpaceWeb billing fields")}
 if b.Date==""&&(len(b.Days)==0||bytes.Equal(b.Days,[]byte("null"))){return "",0,nil}
 days,e:=number(b.Days)
 date,e2:=time.Parse("02.01.2006",b.Date)
 if e!=nil||e2!=nil||days!=math.Trunc(days)||days < -365000||days>365000{return "",0,errors.New("invalid SpaceWeb billing fields")}
 return date.Format("2006-01-02"),int(days),nil
}

// Technical domain listing only. Custom domains and pagination semantics
// still require live verification; do not treat these results as exhaustive.
func(s *SpaceWeb) TechnicalDomains(ctx context.Context,token string)([]string,error){
 raw,e:=s.call(ctx,"sites",token,map[string]any{"page":1,"perPage":20});if e!=nil{return nil,e}
 var sites []struct{DomainTech string `json:"domainTech"`}
 if json.Unmarshal(raw,&sites)!=nil||sites==nil{return nil,errors.New("invalid SpaceWeb sites response")}
 out:=[]string{};seen:=map[string]bool{}
 for _,site:=range sites{
  host:=strings.ToLower(strings.TrimSuffix(strings.TrimSpace(site.DomainTech),"."))
  if host!=""&&!seen[host]{seen[host]=true;out=append(out,host)}
 }
 return out,nil
}
