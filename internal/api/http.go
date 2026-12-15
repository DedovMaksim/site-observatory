// Package api provides a read-only, bearer-token protected REST API.
package api

import (
 "database/sql"
 "encoding/json"
 "errors"
 "net/http"
 "strconv"
 "strings"

 "example.com/site-observatory/internal/observatory"
 "example.com/site-observatory/internal/storage"
)

type Handler struct{db *storage.DB;svc *observatory.Service}
func New(db *storage.DB)http.Handler{
 h:=&Handler{db:db,svc:observatory.New(db)}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /api/v1/summary",h.summary)
 mux.HandleFunc("GET /api/v1/monitors",h.monitors)
 mux.HandleFunc("GET /api/v1/monitors/{id}",h.monitor)
 mux.HandleFunc("GET /api/v1/incidents",h.incidents)
 mux.HandleFunc("GET /api/v1/domains",h.domains)
 mux.HandleFunc("GET /api/v1/monitors/{id}/seo-issues",h.seo)
 mux.HandleFunc("GET /api/v1/monitors/{id}/indexability",h.indexability)
 mux.HandleFunc("GET /api/v1/monitors/{id}/seo-page",h.seoPage)
 mux.HandleFunc("GET /api/v1/monitors/{id}/seo-conflicts",h.seoConflicts)
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Cache-Control","no-store")
  w.Header().Set("X-Content-Type-Options","nosniff")
  w.Header().Set("Referrer-Policy","no-referrer")
  // Never accept API credentials in query strings or cookies.
  values:=r.Header.Values("Authorization")
  value:=""
  if len(values)==1{value=values[0]}
  if !strings.HasPrefix(value,"Bearer ") || !db.ValidAPIKey(strings.TrimPrefix(value,"Bearer ")) {
   w.Header().Set("WWW-Authenticate",`Bearer realm="Site Observatory API"`)
   sendError(w,http.StatusUnauthorized,"invalid_api_key")
   return
  }
  mux.ServeHTTP(w,r)
 })
}
func sendJSON(w http.ResponseWriter,status int,data any){
 w.Header().Set("Content-Type","application/json; charset=utf-8")
 w.WriteHeader(status)
 _=json.NewEncoder(w).Encode(data)
}
func sendError(w http.ResponseWriter,status int,code string){sendJSON(w,status,map[string]string{"error":code})}
func internal(w http.ResponseWriter){sendError(w,500,"internal_error")}
func parseID(w http.ResponseWriter,r *http.Request)(int64,bool){
 id,e:=strconv.ParseInt(r.PathValue("id"),10,64)
 if e!=nil||id<=0{sendError(w,400,"invalid_monitor_id");return 0,false}
 return id,true
}
func(h *Handler) summary(w http.ResponseWriter,r *http.Request){
 value,e:=h.svc.Summary();if e!=nil{internal(w);return}
 sendJSON(w,200,value)
}
func(h *Handler) monitors(w http.ResponseWriter,r *http.Request){
 values,e:=h.svc.Monitors();if e!=nil{internal(w);return}
 sendList(w,r,"monitors",values)
}
func(h *Handler) monitor(w http.ResponseWriter,r *http.Request){
 id,ok:=parseID(w,r);if !ok{return}
 value,e:=h.svc.MonitorDetail(id)
 if errors.Is(e,sql.ErrNoRows){sendError(w,404,"monitor_not_found");return}
 if e!=nil{internal(w);return}
 sendJSON(w,200,value)
}
func(h *Handler) incidents(w http.ResponseWriter,r *http.Request){
 n,offset,ok:=pagination(w,r,25);if !ok{return}
 id:=int64(0)
 if raw:=r.URL.Query().Get("monitor_id");raw!=""{
  var e error
  id,e=strconv.ParseInt(raw,10,64)
  if e!=nil||id<=0{sendError(w,400,"invalid_monitor_id");return}
 }
 values,e:=h.svc.IncidentsPage(id,n,offset)
 if errors.Is(e,sql.ErrNoRows){sendError(w,404,"monitor_not_found");return}
 if e!=nil{internal(w);return}
 sendJSON(w,200,values)
}
func(h *Handler) domains(w http.ResponseWriter,r *http.Request){
 values,e:=h.svc.Domains();if e!=nil{internal(w);return}
 sendList(w,r,"domains",values)
}
func(h *Handler) seo(w http.ResponseWriter,r *http.Request){
 id,ok:=parseID(w,r);if !ok{return}
 n,offset,ok:=pagination(w,r,100);if !ok{return}
 q:=r.URL.Query()
 filter:=observatory.SEOFilter{Limit:n,Offset:offset,Canonical:q.Get("canonical"),Title:q.Get("title"),Description:q.Get("description"),H1:q.Get("h1"),ExtendedIssue:q.Get("extended_issue")}
 if filter.Canonical!=""&&filter.Canonical!="missing"&&filter.Canonical!="present"&&filter.Canonical!="mismatch"{sendError(w,400,"invalid_canonical_filter");return}
 if filter.Title!=""&&filter.Title!="missing"&&filter.Title!="present"{sendError(w,400,"invalid_title_filter");return}
 if raw:=q.Get("http_status");raw!=""{v,e:=strconv.Atoi(raw);if e!=nil||(v!=0&&(v<100||v>599)){sendError(w,400,"invalid_http_status");return};filter.HTTPStatus=&v}
 if raw:=q.Get("noindex");raw!=""{if raw!="true"&&raw!="false"{sendError(w,400,"invalid_noindex");return};v:=raw=="true";filter.Noindex=&v}
 if !observatory.SEOExtendedFiltersValid(filter){sendError(w,400,"invalid_extended_seo_filter");return}
 values,e:=h.svc.SEOIssuesPage(id,filter)
 if errors.Is(e,sql.ErrNoRows){sendError(w,404,"monitor_not_found");return}
 if e!=nil{internal(w);return}
 sendJSON(w,200,values)
}

func pagination(w http.ResponseWriter,r *http.Request,defaultLimit int)(int,int,bool){
 n,offset:=defaultLimit,0
 if raw:=r.URL.Query().Get("limit");raw!=""{v,e:=strconv.Atoi(raw);if e!=nil||v<1||v>1000{sendError(w,400,"invalid_limit");return 0,0,false};n=v}
 if raw:=r.URL.Query().Get("offset");raw!=""{v,e:=strconv.Atoi(raw);if e!=nil||v<0||v>10000000{sendError(w,400,"invalid_offset");return 0,0,false};offset=v}
 return n,offset,true
}

// Existing unpaginated monitor/domain calls retain their full-list behavior.
// Explicit pagination is opt-in to avoid silently truncating legacy clients.
func sendList[T any](w http.ResponseWriter,r *http.Request,key string,values []T){
 q:=r.URL.Query()
 if !q.Has("limit")&&!q.Has("offset"){sendJSON(w,200,map[string]any{key:values});return}
 n,offset,ok:=pagination(w,r,100);if !ok{return}
 total:=len(values)
 start:=min(offset,total);end:=min(start+n,total)
 next:=any(nil);more:=end<total
 if more{next=end}
 sendJSON(w,200,map[string]any{key:values[start:end],"total":total,"limit":n,"offset":offset,"returned":end-start,"has_more":more,"next_offset":next})
}
