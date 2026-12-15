package api

import (
 "database/sql"
 "errors"
 "net/http"
 "net/url"

 "example.com/site-observatory/internal/observatory"
)

func(h *Handler) seoConflicts(w http.ResponseWriter,r *http.Request){
 id,ok:=parseID(w,r);if !ok{return}
 q,err:=url.ParseQuery(r.URL.RawQuery)
 if err!=nil{sendError(w,400,"invalid_conflict_filter");return}
 for _,key:=range []string{"limit","offset","severity","scope","code"}{
  if len(q[key])>1{sendError(w,400,"invalid_conflict_filter");return}
 }
 n,offset,ok:=pagination(w,r,100);if !ok{return}
 f:=observatory.SEOConflictFilter{Limit:n,Offset:offset,Severity:q.Get("severity"),Scope:q.Get("scope"),Code:q.Get("code")}
 if !observatory.SEOConflictFiltersValid(f){sendError(w,400,"invalid_conflict_filter");return}
 v,err:=h.svc.SEOConflicts(r.Context(),id,f)
 switch{
 case errors.Is(err,sql.ErrNoRows):sendError(w,404,"monitor_not_found")
 case errors.Is(err,observatory.ErrInvalidConflictFilter):sendError(w,400,"invalid_conflict_filter")
 case err!=nil:internal(w)
 default:sendJSON(w,200,v)
 }
}
