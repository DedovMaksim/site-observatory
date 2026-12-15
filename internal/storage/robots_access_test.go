package storage

import (
 "context"
 "errors"
 "path/filepath"
 "testing"
 "time"
)

func TestStoredRobotsAccess(t *testing.T){
 db,err:=Open(filepath.Join(t.TempDir(),"robots.db"));if err!=nil{t.Fatal(err)};defer db.Close()
 ctx:=context.Background()
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 if err=db.ConfigureRobots(id,true);err!=nil{t.Fatal(err)}
 load:=func(now time.Time)RobotsAccessEvaluator{t.Helper();e,err:=db.LoadRobotsAccess(ctx,id,now);if err!=nil{t.Fatal(err)};return e}
 raw:="https://example.com/private/a"
 if got:=load(time.Now()).Evaluate(raw);got.All.Status!="unknown"{t.Fatalf("pending %+v",got)}
 if err=db.RecordRobotsForSite(ctx,id,"https://example.com","User-agent: *\nDisallow: /private/\nUser-agent: Googlebot\nAllow: /");err!=nil{t.Fatal(err)}
 e:=load(time.Now())
 if got:=e.Evaluate(raw);got.All.Status!="blocked"||got.Googlebot.Status!="allowed"||got.Yandex.Status!="blocked"{t.Fatalf("rules %+v",got)}
 for _,u:=range []string{"http://example.com/private/a","https://other.example.com/private/a","https://example.com:80/private/a"}{
  if got:=e.Evaluate(u);got.Reason!="origin_mismatch"||got.All.Status!="unknown"{t.Fatalf("origin %+v",got)}
 }
 if got:=load(time.Now().Add(25*time.Hour)).Evaluate(raw);got.Reason!="stale_snapshot"{t.Fatalf("stale %+v",got)}
 if _,err=db.Exec("DELETE FROM robots_snapshot_origin WHERE monitor_id=?",id);err!=nil{t.Fatal(err)}
 if got:=load(time.Now()).Evaluate(raw);got.Reason!="missing_provenance"{t.Fatalf("legacy %+v",got)}
 if err=db.RecordRobotsForSite(ctx,id,"https://example.com","");err!=nil{t.Fatal(err)}
 if got:=load(time.Now()).Evaluate(raw);got.All.Status!="allowed"{t.Fatalf("empty %+v",got)}
 if err=db.RecordRobotsError(ctx,id,errors.New("timeout"));err!=nil{t.Fatal(err)}
 if got:=load(time.Now()).Evaluate(raw);got.Reason!="unavailable"{t.Fatalf("error %+v",got)}
 if err=db.ConfigureRobots(id,false);err!=nil{t.Fatal(err)}
 if got:=load(time.Now()).Evaluate(raw);got.Reason!="disabled"{t.Fatalf("disabled %+v",got)}
}
