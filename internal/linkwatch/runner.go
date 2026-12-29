// Package linkwatch exposes bounded batches for future manual and scheduled
// use. Nothing starts a background worker in this release.
package linkwatch

import (
 "context"
 "errors"
 "sync"
 "time"

 "example.com/site-observatory/internal/linkcheck"
 "example.com/site-observatory/internal/storage"
)

var ErrBusy=errors.New("link check batch already running")

type Runner struct {
 db *storage.DB
 probe func(context.Context,string,bool)linkcheck.Result
 mu sync.Mutex
 pause time.Duration
 now func()time.Time
}

func New(db *storage.DB)*Runner{
 return &Runner{db:db,probe:linkcheck.New().Probe,pause:2*time.Second,now:time.Now}
}

// RunBatch checks at most five eligible unique targets, sequentially.
// Use one shared Runner for all sites in the process. Cancellation never
// saves a partial observation as a fresh result.
func(r *Runner) RunBatch(ctx context.Context,monitorID int64,includeExternal bool)(int,error){
 if !r.mu.TryLock(){return 0,ErrBusy};defer r.mu.Unlock()
 items,err:=r.db.LinkTargetsDue(ctx,monitorID,r.now(),storage.LinkBatchLimit,includeExternal)
 if err!=nil{return 0,err}
 saved:=0
 attempted:=false
 for _,item:=range items{
  if err=ctx.Err();err!=nil{return saved,err}
  if attempted&&r.pause>0{
   t:=time.NewTimer(r.pause)
   select{case <-ctx.Done():t.Stop();return saved,ctx.Err();case <-t.C:}
  }
  ready,err:=r.db.LinkTargetReady(ctx,item)
  if err!=nil{return saved,err}
  if !ready{continue}
  attempted=true
  result:=r.probe(ctx,item.URL,includeExternal)
  if err=ctx.Err();err!=nil{return saved,err}
  ok,err:=r.db.SaveLinkCheck(ctx,item,result,r.now())
  if err!=nil{return saved,err}
  if ok{saved++}
 }
 return saved,nil
}
