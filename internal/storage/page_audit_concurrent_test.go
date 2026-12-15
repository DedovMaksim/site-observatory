package storage

import (
 "context"
 "fmt"
 "path/filepath"
 "testing"
 "time"
)

func TestConcurrentSEOObservationSnapshot(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"concurrent.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 id,e:=db.CreateMonitor("Example","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 a,b:="https://example.com/a","https://example.com/b"
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.ConfigureRobots(id,true);e!=nil{t.Fatal(e)}
 if e=db.RecordRobotsForSite(ctx,id,"https://example.com","User-agent: *\nAllow: /");e!=nil{t.Fatal(e)}
 // Change sitemap membership and robots rules atomically to make a mixed
 // read snapshot observable: the only sitemap URL must always be blocked.
 write:=func(raw,previous,path string)error{
  tx,e:=db.BeginTx(ctx,nil);if e!=nil{return e};defer tx.Rollback()
  if _,e=tx.ExecContext(ctx,"DELETE FROM sitemap_urls WHERE monitor_id=? AND url=?",id,previous);e!=nil{return e}
  if _,e=tx.ExecContext(ctx,"INSERT INTO sitemap_urls(monitor_id,url) VALUES(?,?)",id,raw);e!=nil{return e}
  if _,e=tx.ExecContext(ctx,"UPDATE robots_settings SET content=? WHERE monitor_id=?","User-agent: *\nDisallow: "+path,id);e!=nil{return e}
  return tx.Commit()
 }
 if e=write(a,b,"/a");e!=nil{t.Fatal(e)}
 done:=make(chan error,1)
 go func(){
  for i:=0;i<80;i++{raw,previous,path:=b,a,"/b";if i%2==1{raw,previous,path=a,b,"/a"};if e:=write(raw,previous,path);e!=nil{done<-e;return}}
  done<-nil
 }()
 var readErr error
 for i:=0;i<80;i++{
  rows,e:=db.PageConflictObservations(ctx,id,time.Now());if e!=nil{readErr=e;break}
  if len(rows)!=1{readErr=fmt.Errorf("unexpected membership: %d",len(rows));break}
  for raw,row:=range rows{if row.CrawlAccess.Googlebot.Status!="blocked"{readErr=fmt.Errorf("mixed snapshot for %s: %+v",raw,row.CrawlAccess);break}}
  if readErr!=nil{break}
 }
 if e=<-done;e!=nil{t.Fatal(e)}
 if readErr!=nil{t.Fatal(readErr)}
}
