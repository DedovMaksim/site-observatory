package api

import (
 "database/sql"
 "errors"
 "net/http"
)

func(h *Handler) indexability(w http.ResponseWriter,r *http.Request){
 id,ok:=parseID(w,r);if !ok{return}
 v,err:=h.svc.Indexability(r.Context(),id)
 if errors.Is(err,sql.ErrNoRows){sendError(w,404,"monitor_not_found");return}
 if err!=nil{internal(w);return}
 sendJSON(w,200,v)
}
