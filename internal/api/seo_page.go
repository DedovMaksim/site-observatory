package api

import (
 "database/sql"
 "errors"
 "net/http"
 "net/url"

 "example.com/site-observatory/internal/observatory"
)

func(h *Handler) seoPage(w http.ResponseWriter,r *http.Request){
 id,ok:=parseID(w,r);if !ok{return}
 q,err:=url.ParseQuery(r.URL.RawQuery)
 if err!=nil||len(q["url"])!=1||!observatory.SEOPageURLValid(q.Get("url")){sendError(w,400,"invalid_page_url");return}
 v,err:=h.svc.SEOPageDiagnostics(r.Context(),id,q.Get("url"))
 switch{
 case errors.Is(err,sql.ErrNoRows):sendError(w,404,"monitor_not_found")
 case errors.Is(err,observatory.ErrSEOPageNotFound):sendError(w,404,"page_not_found")
 case errors.Is(err,observatory.ErrInvalidSEOPageURL):sendError(w,400,"invalid_page_url")
 case err!=nil:internal(w)
 default:sendJSON(w,200,v)
 }
}
