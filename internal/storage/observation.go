package storage

import(
 "context"
 "database/sql"
 "time"
)

// Historical rows without interval/revision metadata have no reliable time
// estimate. The check-count metric continues to include those rows.
func(d *DB) MigrateObservation()error{
 _,e:=d.Exec(`CREATE TABLE IF NOT EXISTS observation_epochs (
 monitor_id INTEGER PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
 revision INTEGER NOT NULL
 );
 CREATE TABLE IF NOT EXISTS check_observations (
 check_id INTEGER PRIMARY KEY REFERENCES checks(id) ON DELETE CASCADE,
 interval_sec INTEGER NOT NULL,
 revision INTEGER NOT NULL
 );`)
 return e
}
func recordObservation(ctx context.Context,tx *sql.Tx,id,checkID int64)error{
 _,e:=tx.ExecContext(ctx,`INSERT INTO check_observations(check_id,interval_sec,revision)
 SELECT ?,m.interval_sec,COALESCE(o.revision,1) FROM monitors m LEFT JOIN observation_epochs o ON o.monitor_id=m.id WHERE m.id=?`,checkID,id)
 return e
}
type observationQuery interface{
 QueryContext(context.Context,string,...any)(*sql.Rows,error)
 QueryRowContext(context.Context,string,...any)*sql.Row
}
func uptimeBetween(ctx context.Context,q observationQuery,id int64,since,until time.Time)(UptimeStats,error){
 var s UptimeStats
 e:=q.QueryRowContext(ctx,`SELECT COUNT(*),COALESCE(SUM(success),0),CAST(COALESCE(AVG(latency_ms),0) AS INTEGER) FROM checks WHERE monitor_id=? AND checked_at>=? AND checked_at<=?`,id,since.UTC().Format(time.RFC3339),until.UTC().Format(time.RFC3339)).Scan(&s.Total,&s.Successful,&s.AvgLatency)
 if e!=nil{return s,e}
 if s.Total>0{s.Uptime=100*float64(s.Successful)/float64(s.Total)}
 o,e:=observationBetween(ctx,q,id,since,until)
 s.ObservedSeconds=o.ObservedSeconds;s.AvailableSeconds=o.AvailableSeconds;s.WindowSeconds=o.WindowSeconds;s.TimeUptime=o.TimeUptime;s.Coverage=o.Coverage
 return s,e
}

// Estimate only bounded intervals between consecutive observations of the same
// configuration. Do not extrapolate beyond the last check or across long gaps.
// Include the last check before the window so a known interval can be clipped.
func observationBetween(ctx context.Context,q observationQuery,id int64,since,until time.Time)(UptimeStats,error){
 var s UptimeStats
 lo,hi:=since.Unix(),until.Unix()
 if hi<=lo{return s,nil}
 s.WindowSeconds=hi-lo
 start,end:=since.UTC().Format(time.RFC3339),until.UTC().Format(time.RFC3339)
 rows,e:=q.QueryContext(ctx,`SELECT c.checked_at,c.success,o.interval_sec,o.revision FROM checks c LEFT JOIN check_observations o ON o.check_id=c.id
 WHERE c.monitor_id=? AND c.checked_at<=? AND (c.checked_at>=? OR c.id=(SELECT id FROM checks WHERE monitor_id=? AND checked_at<? ORDER BY checked_at DESC,id DESC LIMIT 1))
 ORDER BY c.checked_at,c.id`,id,end,start,id,start)
 if e!=nil{return s,e};defer rows.Close()
 var prevAt int64
 var prevInterval,prevRevision sql.NullInt64
 var prevSuccess int
 havePrev:=false
 for rows.Next(){
  var raw string;var success int;var interval,revision sql.NullInt64
  if e=rows.Scan(&raw,&success,&interval,&revision);e!=nil{return s,e}
  t,err:=time.Parse(time.RFC3339,raw)
  if err!=nil{havePrev=false;continue}
  at:=t.Unix()
  if havePrev&&prevInterval.Valid&&interval.Valid&&prevRevision.Valid&&revision.Valid&&prevRevision.Int64==revision.Int64&&prevInterval.Int64==interval.Int64&&prevInterval.Int64>0{
   gap:=at-prevAt
   if gap>0&&gap<=2*prevInterval.Int64+5{
    duration:=min(at,hi)-max(prevAt,lo)
    if duration>0{s.ObservedSeconds+=duration;if prevSuccess==1{s.AvailableSeconds+=duration}}
   }
  }
  prevAt,prevSuccess,prevInterval,prevRevision=at,success,interval,revision;havePrev=true
 }
 if e=rows.Err();e!=nil{return s,e}
 s.Coverage=100*float64(s.ObservedSeconds)/float64(s.WindowSeconds)
 if s.ObservedSeconds>0{v:=100*float64(s.AvailableSeconds)/float64(s.ObservedSeconds);s.TimeUptime=&v}
 return s,nil
}
