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

// FirstVDS only reads the VDS list. No mutation methods are exposed.
type FirstVDS struct{ client *http.Client }
type FirstVDSService struct {
 ID, Name, Domain, IP, Plan, Status, StatusMessage, Cost, ExpirationDate string
}

func NewFirstVDS()*FirstVDS{
 return &FirstVDS{client:&http.Client{Timeout:15*time.Second,Transport:&http.Transport{Proxy:nil},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}}
}

type billField struct { Value string `json:"$"` }

func(f *FirstVDS) Services(ctx context.Context,login,password string)([]FirstVDSService,error){
 login=strings.TrimSpace(login)
 if login==""||len(login)>150||strings.ContainsAny(login,":\r\n")||password==""||len(password)>1024{return nil,errors.New("invalid FirstVDS credentials")}
 form:=url.Values{"authinfo":{login+":"+password},"func":{"vds"},"out":{"json"}}
 req,e:=http.NewRequestWithContext(ctx,http.MethodPost,"https://my.firstvds.ru/billmgr",strings.NewReader(form.Encode()))
 if e!=nil{return nil,errors.New("cannot create FirstVDS request")}
 req.Header.Set("Content-Type","application/x-www-form-urlencoded")
 req.Header.Set("Accept","application/json")
 resp,e:=f.client.Do(req)
 if e!=nil{return nil,errors.New("FirstVDS connection failed")}
 defer resp.Body.Close()
 if resp.StatusCode==401||resp.StatusCode==403{return nil,errors.New("FirstVDS authorization rejected")}
 if resp.StatusCode!=200{return nil,errors.New("FirstVDS HTTP error")}
 data,e:=io.ReadAll(io.LimitReader(resp.Body,4*1024*1024+1))
 if e!=nil||len(data)>4*1024*1024{return nil,errors.New("FirstVDS response too large or unreadable")}
 var envelope struct{
  Doc *struct{
   Error json.RawMessage `json:"error"`
   Elem []struct{
    ID billField `json:"id"`
    Name billField `json:"serverid"`
    Domain billField `json:"domain"`
    IP billField `json:"ip"`
    Plan billField `json:"pricelist"`
    Status billField `json:"status"`
    StatusMessage billField `json:"status_msg"`
    Cost billField `json:"cost"`
    Expiry billField `json:"expiredate"`
   } `json:"elem"`
  } `json:"doc"`
 }
 if json.Unmarshal(data,&envelope)!=nil||envelope.Doc==nil{return nil,errors.New("invalid FirstVDS response")}
 d:=envelope.Doc
 if len(d.Error)>0&&string(d.Error)!="null"{return nil,errors.New("FirstVDS API rejected request")}
 // An explicit empty list is valid. An absent list is ambiguous and must
 // not overwrite an existing successful snapshot.
 if d.Elem==nil{return nil,errors.New("missing FirstVDS service list")}
 out:=make([]FirstVDSService,0,len(d.Elem));seen:=map[string]bool{}
 for _,s:=range d.Elem{
  id,e:=strconv.ParseUint(strings.TrimSpace(s.ID.Value),10,64)
  if e!=nil||id==0{return nil,errors.New("invalid FirstVDS service ID")}
  key:=strconv.FormatUint(id,10)
  if seen[key]{return nil,errors.New("duplicate FirstVDS service ID")};seen[key]=true
  expiry:=strings.TrimSpace(s.Expiry.Value)
  if expiry!=""{v,e:=time.Parse("2006-01-02",expiry);if e!=nil||v.Year()<1{return nil,errors.New("invalid FirstVDS expiration date")}}
  out=append(out,FirstVDSService{ID:key,Name:s.Name.Value,Domain:s.Domain.Value,IP:s.IP.Value,Plan:s.Plan.Value,Status:s.Status.Value,StatusMessage:s.StatusMessage.Value,Cost:s.Cost.Value,ExpirationDate:expiry})
 }
 return out,nil
}
