package storage

import (
 "context"
 "database/sql"
 "fmt"
 "time"
)

func (d *DB) MigrateSlowMonitoring() error {
 _,err:=d.Exec(`CREATE TABLE IF NOT EXISTS slow_monitoring (
 monitor_id INTEGER PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
 threshold_ms INTEGER NOT NULL DEFAULT 2000 CHECK(threshold_ms BETWEEN 0 AND 60000),
 active INTEGER NOT NULL DEFAULT 0,
 slow_count INTEGER NOT NULL DEFAULT 0,
 fast_count INTEGER NOT NULL DEFAULT 0
 );
 CREATE TABLE IF NOT EXISTS critical_slow_monitoring (
 monitor_id INTEGER PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
 active INTEGER NOT NULL DEFAULT 0,
 slow_count INTEGER NOT NULL DEFAULT 0,
 fast_count INTEGER NOT NULL DEFAULT 0
 );
 CREATE TABLE IF NOT EXISTS slow_check_samples (
 check_id INTEGER PRIMARY KEY REFERENCES checks(id) ON DELETE CASCADE,
 threshold_ms INTEGER NOT NULL,
 critical_confirmed INTEGER NOT NULL DEFAULT 0
 );`)
 return err
}
func slowThreshold(values []int)(int,error){
 n:=2000
 if len(values)>0{n=values[0]}
 if n<0||n>60000{return 0,fmt.Errorf("invalid slow threshold")}
 return n,nil
}
func setSlowThreshold(tx *sql.Tx,id int64,n int)error{
 _,err:=tx.Exec(`INSERT INTO slow_monitoring(monitor_id,threshold_ms) VALUES(?,?) ON CONFLICT(monitor_id) DO UPDATE SET threshold_ms=excluded.threshold_ms,active=0,slow_count=0,fast_count=0`,id,n)
 return err
}
func recordSlow(ctx context.Context,tx *sql.Tx,id int64,name,target,status string,c Check,checkID int64)error{
 var enabled int
 if err:=tx.QueryRowContext(ctx,`SELECT enabled FROM monitors WHERE id=?`,id).Scan(&enabled);err!=nil{return err}
 if enabled==0{return nil}
 if _,err:=tx.ExecContext(ctx,`INSERT OR IGNORE INTO slow_monitoring(monitor_id) VALUES(?)`,id);err!=nil{return err}
 var threshold,active,slow,fast int
 if err:=tx.QueryRowContext(ctx,`SELECT threshold_ms,active,slow_count,fast_count FROM slow_monitoring WHERE monitor_id=?`,id).Scan(&threshold,&active,&slow,&fast);err!=nil{return err}
 switch{
 case threshold==0||status=="DOWN":
  active,slow,fast=0,0,0
 case !c.Success:
  slow,fast=0,0
 case c.Latency>int64(threshold):
  slow=min(slow+1,3);fast=0
  if active==0&&slow>=3&&status=="UP"{
   active=1
  }
 default:
  fast=min(fast+1,2);slow=0
  if active==1&&fast>=2{
   active=0
  }
 }
 if _,err:=tx.ExecContext(ctx,`UPDATE slow_monitoring SET active=?,slow_count=?,fast_count=? WHERE monitor_id=?`,active,slow,fast,id);err!=nil{return err}
 return recordCriticalSlow(ctx,tx,id,name,target,status,c,threshold,checkID)
}

const criticalSlowFactor = 3

// Keep the ordinary slow indicator unchanged. Only a separate critical
// episode can generate an immediate message; legacy slow state is not promoted.
func recordCriticalSlow(ctx context.Context,tx *sql.Tx,id int64,name,target,status string,c Check,threshold int,checkID int64)error{
 if _,e:=tx.ExecContext(ctx,"INSERT OR IGNORE INTO critical_slow_monitoring(monitor_id) VALUES(?)",id);e!=nil{return e}
 var active,slow,fast int
 if e:=tx.QueryRowContext(ctx,"SELECT active,slow_count,fast_count FROM critical_slow_monitoring WHERE monitor_id=?",id).Scan(&active,&slow,&fast);e!=nil{return e}
 limit:=int64(threshold)*criticalSlowFactor
 var message string
 switch{
 case threshold==0||status=="DOWN":
  active,slow,fast=0,0,0
 case !c.Success:
  slow,fast=0,0
 case c.Latency>=limit:
  slow=min(slow+1,3);fast=0
  if active==0&&slow>=3&&status=="UP"{
   active=1
   message=fmt.Sprintf("🟠 Критическое замедление: %s\n%s\nВремя ответа: %d мс\nДопустимый порог: %d мс\nКритический порог: %d мс\nHTTP-статус: %d\nВремя проверки: %s",name,target,c.Latency,threshold,limit,c.Code,notificationTime(c.CheckedAt))
  }
 case c.Latency<=int64(threshold):
  slow=0;fast=min(fast+1,2)
  if active==1&&fast>=2{
   active=0
   message=fmt.Sprintf("🟢 Скорость ответа восстановлена после критического замедления: %s\n%s\nВремя ответа: %d мс\nДопустимый порог: %d мс\nВремя проверки: %s",name,target,c.Latency,threshold,notificationTime(c.CheckedAt))
  }
 default:
  slow,fast=0,0
 }
 if _,e:=tx.ExecContext(ctx,"UPDATE critical_slow_monitoring SET active=?,slow_count=?,fast_count=? WHERE monitor_id=?",active,slow,fast,id);e!=nil{return e}
 if c.Success&&threshold>0&&c.Latency>int64(threshold){
  confirmed:=active==1&&c.Latency>=limit
  if _,e:=tx.ExecContext(ctx,"INSERT INTO slow_check_samples(check_id,threshold_ms,critical_confirmed) VALUES(?,?,?)",checkID,threshold,confirmed);e!=nil{return e}
 }
 if message!=""{
  _,e:=tx.ExecContext(ctx,`INSERT INTO telegram_outbox(message,next_attempt_at) SELECT ?,? FROM telegram_settings WHERE id=1 AND enabled=1`,message,time.Now().UTC().Format(time.RFC3339))
  return e
 }
 return nil
}
