package mcp

import (
 "database/sql"
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "strconv"
 "strings"
 "time"

 "example.com/site-observatory/internal/observatory"
)

// RemoteService implements Service using the existing read-only REST API.
type RemoteService struct {
 base string
 key string
 client *http.Client
}

var _ Service = (*RemoteService)(nil)

func NewRemoteService(base, key string) (*RemoteService, error) {
 u, err := url.Parse(base)
 if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
  return nil, errors.New("API base must be an HTTPS origin without credentials, path, query or fragment")
 }
 if strings.TrimSpace(key) == "" || strings.ContainsAny(key, "\r\n") {
  return nil, errors.New("API key is missing or invalid")
 }
 return &RemoteService{base: strings.TrimRight(u.String(), "/") + "/api/v1", key: key, client: &http.Client{
  Timeout: 30*time.Second,
  CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
 }}, nil
}

func (s *RemoteService) get(path string, q url.Values, dst any) error {
 return s.getContext(context.Background(),path,q,dst)
}

func (s *RemoteService) getContext(ctx context.Context,path string,q url.Values,dst any)error{
 endpoint := s.base + path
 if len(q)>0 { endpoint += "?" + q.Encode() }
 req, err := http.NewRequestWithContext(ctx,http.MethodGet, endpoint, nil)
 if err != nil { return errors.New("invalid API request") }
 req.Header.Set("Authorization", "Bearer "+s.key)
 req.Header.Set("Accept", "application/json")
 res, err := s.client.Do(req)
 if err != nil { return errors.New("API connection failed") }
 defer res.Body.Close()
 if res.StatusCode == http.StatusNotFound {
  if strings.HasSuffix(path,"/seo-page")||strings.HasSuffix(path,"/seo-conflicts")||strings.HasSuffix(path,"/indexability"){
   var v struct{Error string `json:"error"`}
   if json.NewDecoder(io.LimitReader(res.Body,4096)).Decode(&v)==nil{
    switch v.Error{
    case "page_not_found":if strings.HasSuffix(path,"/seo-page"){return observatory.ErrSEOPageNotFound}
    case "monitor_not_found":return sql.ErrNoRows
    }
   }
   return errors.New("SEO API endpoint not available; check server version")
  }
  return sql.ErrNoRows
 }
 if res.StatusCode != http.StatusOK { return fmt.Errorf("API returned HTTP %d", res.StatusCode) }
 const maxBody = 32 << 20
 b, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
 if err != nil || len(b)>maxBody { return errors.New("API response unreadable or too large") }
 if len(b)==0||!strings.HasPrefix(strings.TrimSpace(string(b)),"{"){return errors.New("invalid API JSON response")}
 if err := json.Unmarshal(b,dst); err != nil { return errors.New("invalid API JSON response") }
 return nil
}

func (s *RemoteService) Summary() (v observatory.Summary, err error) {
 err = s.get("/summary",nil,&v); return
}
func (s *RemoteService) Monitors() ([]observatory.Monitor,error) {
 var v struct { Monitors []observatory.Monitor `json:"monitors"` }
 err := s.get("/monitors",nil,&v); return v.Monitors,err
}
func (s *RemoteService) MonitorDetail(id int64) (v observatory.MonitorDetail,err error) {
 err=s.get("/monitors/"+strconv.FormatInt(id,10),nil,&v);return
}
func (s *RemoteService) Incidents(id int64,n int) ([]observatory.Incident,error) {
 q:=url.Values{"limit":{strconv.Itoa(n)}}
 if id>0 { q.Set("monitor_id",strconv.FormatInt(id,10)) }
 var v struct { Incidents []observatory.Incident `json:"incidents"` }
 err:=s.get("/incidents",q,&v);return v.Incidents,err
}
func (s *RemoteService) Domains() ([]observatory.Domain,error) {
 var v struct { Domains []observatory.Domain `json:"domains"` }
 err:=s.get("/domains",nil,&v);return v.Domains,err
}
func (s *RemoteService) SEOIssues(id int64,n int) ([]observatory.SEOIssue,error) {
 var v struct { Issues []observatory.SEOIssue `json:"issues"` }
 err:=s.get("/monitors/"+strconv.FormatInt(id,10)+"/seo-issues",url.Values{"limit":{strconv.Itoa(n)}},&v)
 return v.Issues,err
}
func (s *RemoteService) SEOIssuesPage(id int64,f observatory.SEOFilter) (v observatory.SEOPage,err error) {
 q:=url.Values{"limit":{strconv.Itoa(f.Limit)},"offset":{strconv.Itoa(f.Offset)}}
 for k,value:=range map[string]string{"canonical":f.Canonical,"title":f.Title,"description":f.Description,"h1":f.H1,"extended_issue":f.ExtendedIssue} {
  if value!="" { q.Set(k,value) }
 }
 if f.HTTPStatus!=nil { q.Set("http_status",strconv.Itoa(*f.HTTPStatus)) }
 if f.Noindex!=nil { q.Set("noindex",strconv.FormatBool(*f.Noindex)) }
 err=s.get("/monitors/"+strconv.FormatInt(id,10)+"/seo-issues",q,&v);return
}

func(s *RemoteService) Indexability(ctx context.Context,id int64)(v observatory.IndexabilitySummary,err error){
 err=s.getContext(ctx,"/monitors/"+strconv.FormatInt(id,10)+"/indexability",nil,&v)
 if err==nil&&v.MonitorID!=id{err=errors.New("invalid indexability API response")};return
}
func(s *RemoteService) SEOPageDiagnostics(ctx context.Context,id int64,raw string)(v observatory.SEOPageDiagnostics,err error){
 if !observatory.SEOPageURLValid(raw){return v,observatory.ErrInvalidSEOPageURL}
 err=s.getContext(ctx,"/monitors/"+strconv.FormatInt(id,10)+"/seo-page",url.Values{"url":{raw}},&v)
 if err==nil&&(v.MonitorID!=id||v.URL!=raw){err=errors.New("invalid SEO page API response")};return
}
func(s *RemoteService) SEOConflicts(ctx context.Context,id int64,f observatory.SEOConflictFilter)(v observatory.SEOConflictPage,err error){
 if !observatory.SEOConflictFiltersValid(f){return v,observatory.ErrInvalidConflictFilter}
 q:=url.Values{"limit":{strconv.Itoa(f.Limit)},"offset":{strconv.Itoa(f.Offset)}}
 for k,value:=range map[string]string{"severity":f.Severity,"scope":f.Scope,"code":f.Code}{if value!=""{q.Set(k,value)}}
 err=s.getContext(ctx,"/monitors/"+strconv.FormatInt(id,10)+"/seo-conflicts",q,&v)
 if err==nil&&(v.MonitorID!=id||v.Conflicts==nil||v.Limit!=f.Limit||v.Offset!=f.Offset){err=errors.New("invalid SEO conflicts API response")};return
}
