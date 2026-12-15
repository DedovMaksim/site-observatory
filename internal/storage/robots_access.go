package storage

import (
 "context"
 "database/sql"
 "net"
 "net/url"
 "strconv"
 "strings"
 "time"

 "example.com/site-observatory/internal/robots"
)

// RobotsAccess describes crawl access using a stored robots.txt observation.
type RobotsAccess struct {
 Origin, CheckedAt, Reason string
 All, Googlebot, Yandex robots.Decision
}

type RobotsAccessEvaluator struct {
 origin, checkedAt, reason string
 all, googlebot, yandex robots.Evaluator
}

func robotsOrigin(raw string)string{
 u,err:=url.Parse(raw)
 if err!=nil||u.User!=nil||u.Hostname()==""||(u.Scheme!="http"&&u.Scheme!="https"){return ""}
 host:=strings.ToLower(u.Hostname())
 port:=u.Port()
 if strings.HasSuffix(u.Host,":"){return ""}
 if port==""{if u.Scheme=="https"{port="443"}else{port="80"}}else{
  n,err:=strconv.Atoi(port);if err!=nil||n<1||n>65535{return ""};port=strconv.Itoa(n)
 }
 return u.Scheme+"://"+net.JoinHostPort(host,port)
}

// LoadRobotsAccess reads one snapshot and compiles rules once for reuse.
// Old snapshots without origin provenance are deliberately unknown.
func(d *DB) LoadRobotsAccess(ctx context.Context,id int64,now time.Time)(RobotsAccessEvaluator,error){
 return loadRobotsAccess(ctx,d,id,now)
}

// Both DB and Tx implement this narrow interface, allowing callers to read
// robots provenance in the same snapshot as page diagnostics.
func loadRobotsAccess(ctx context.Context,q interface{QueryRowContext(context.Context,string,...any)*sql.Row},id int64,now time.Time)(RobotsAccessEvaluator,error){
 var e RobotsAccessEvaluator
 var enabled int
 var status,content,site string
 var origin,observed sql.NullString
 err:=q.QueryRowContext(ctx,`SELECT r.enabled,r.status,r.content,r.last_checked,m.url,o.origin,o.checked_at
 FROM robots_settings r JOIN monitors m ON m.id=r.monitor_id
 LEFT JOIN robots_snapshot_origin o ON o.monitor_id=r.monitor_id WHERE r.monitor_id=?`,id).Scan(&enabled,&status,&content,&e.checkedAt,&site,&origin,&observed)
 if err==sql.ErrNoRows{e.reason="missing_snapshot";return e,nil}
 if err!=nil{return e,err}
 e.origin=origin.String
 switch{
 case enabled==0:e.reason="disabled"
 case status!="OK":e.reason="unavailable"
 case !origin.Valid||e.origin==""||!observed.Valid||observed.String!=e.checkedAt:e.reason="missing_provenance"
 case robotsOrigin(site)!=e.origin:e.reason="origin_changed"
 default:
  checked,err:=time.Parse(time.RFC3339,e.checkedAt)
  if err!=nil||checked.After(now)||now.Sub(checked)>24*time.Hour{e.reason="stale_snapshot";break}
  rules:=robots.ParseRules(content)
  e.all=rules.Evaluator("*")
  e.googlebot=rules.Evaluator("googlebot")
  e.yandex=rules.Evaluator("yandex")
 }
 return e,nil
}

func(e RobotsAccessEvaluator) Evaluate(raw string) RobotsAccess{
 out:=RobotsAccess{Origin:e.origin,CheckedAt:e.checkedAt,Reason:e.reason}
 if out.Reason==""&&(e.origin==""||robotsOrigin(raw)!=e.origin){out.Reason="origin_mismatch"}
 if out.Reason!=""{
  unknown:=robots.Decision{Status:"unknown",Incomplete:true}
  out.All=unknown;out.Googlebot=unknown;out.Yandex=unknown
  return out
 }
 out.All=e.all.Evaluate(raw)
 out.Googlebot=e.googlebot.Evaluate(raw)
 out.Yandex=e.yandex.Evaluate(raw)
 return out
}
