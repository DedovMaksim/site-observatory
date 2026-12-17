package storage

import (
 "context"
 "database/sql"
 "time"
)

type TelegramSettings struct {
 Enabled bool
 NotifyDown bool
 NotifyUp bool
 ChatID string
 EncryptedToken string
}
type TelegramMessage struct {
 ID int64
 Text string
 Attempts int
 Category NotificationCategory
}
func (d *DB) MigrateTelegram() error {
 tx, err := d.Begin()
 if err != nil {return err}
 defer tx.Rollback()
 _, err = tx.Exec(`
 CREATE TABLE IF NOT EXISTS telegram_settings (
  id INTEGER PRIMARY KEY CHECK(id=1),
  enabled INTEGER NOT NULL DEFAULT 0,
  notify_down INTEGER NOT NULL DEFAULT 1,
  notify_up INTEGER NOT NULL DEFAULT 1,
  chat_id TEXT NOT NULL DEFAULT '',
  token_ciphertext TEXT NOT NULL DEFAULT ''
 );
 INSERT OR IGNORE INTO telegram_settings(id) VALUES(1);
 CREATE TABLE IF NOT EXISTS telegram_outbox (
  id INTEGER PRIMARY KEY,
  message TEXT NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0,
  next_attempt_at TEXT NOT NULL
 );
 CREATE INDEX IF NOT EXISTS idx_telegram_outbox_due ON telegram_outbox(next_attempt_at);
 CREATE TABLE IF NOT EXISTS daily_reports (report_date TEXT PRIMARY KEY, queued_at TEXT NOT NULL);
 `)
 if err != nil {return err}
 if err = migrateNotificationPreferences(tx); err != nil {return err}
 return tx.Commit()
}
func (d *DB) GetTelegram() (TelegramSettings,error) {
 var s TelegramSettings
 var enabled, down, up int
 err := d.QueryRow(`SELECT enabled,notify_down,notify_up,chat_id,token_ciphertext FROM telegram_settings WHERE id=1`).Scan(&enabled,&down,&up,&s.ChatID,&s.EncryptedToken)
 s.Enabled=enabled==1; s.NotifyDown=down==1; s.NotifyUp=up==1
 return s,err
}
func (d *DB) SaveTelegram(s TelegramSettings) error {
 return saveTelegramSettings(d.DB,s)
}
func saveTelegramSettings(w notificationSettingsWriter,s TelegramSettings) error {
 _,err:=w.Exec(`UPDATE telegram_settings SET enabled=?,notify_down=?,notify_up=?,chat_id=?,token_ciphertext=? WHERE id=1`,
 s.Enabled,s.NotifyDown,s.NotifyUp,s.ChatID,s.EncryptedToken)
 return err
}
func (d *DB) NextTelegramMessage(ctx context.Context) (TelegramMessage,error) {
 var m TelegramMessage
 err:=d.QueryRowContext(ctx,`SELECT id,message,attempts,category FROM telegram_outbox WHERE next_attempt_at<=? ORDER BY id LIMIT 1`,time.Now().UTC().Format(time.RFC3339)).Scan(&m.ID,&m.Text,&m.Attempts,&m.Category)
 return m,err
}
// NextDeliverableTelegramMessage skips muted categories without changing their
// retry schedule. Ambiguous pre-migration rows are held if any switch is off.
// Keep NextTelegramMessage available for inspecting the raw due queue.
func (d *DB) NextDeliverableTelegramMessage(ctx context.Context) (TelegramMessage,error) {
 var m TelegramMessage
 err:=d.QueryRowContext(ctx,`SELECT o.id,o.message,o.attempts,o.category
 FROM telegram_outbox o CROSS JOIN telegram_settings s CROSS JOIN notification_preferences p
 WHERE o.next_attempt_at<=? AND s.id=1 AND p.id=1 AND s.enabled=1
 AND CASE o.category`+notificationCategoryCases+`
 WHEN 'legacy' THEN (s.notify_down=1 AND s.notify_up=1 AND p.slow=1 AND p.domain=1 AND p.hosting=1 AND p.sitemap=1 AND p.robots=1 AND p.pages=1 AND p.daily_report=1)
 ELSE 0 END=1 ORDER BY o.id LIMIT 1`,time.Now().UTC().Format(time.RFC3339)).Scan(&m.ID,&m.Text,&m.Attempts,&m.Category)
 return m,err
}

func (d *DB) MarkTelegramSent(ctx context.Context,id int64) error {
 _,err:=d.ExecContext(ctx,`DELETE FROM telegram_outbox WHERE id=?`,id)
 return err
}
func (d *DB) RetryTelegram(ctx context.Context,id int64,attempts int) error {
 delay:=time.Duration(1<<min(attempts,8))*time.Second
 if delay>15*time.Minute {delay=15*time.Minute}
 _,err:=d.ExecContext(ctx,`UPDATE telegram_outbox SET attempts=?,next_attempt_at=? WHERE id=?`,attempts,time.Now().UTC().Add(delay).Format(time.RFC3339),id)
 return err
}
// EnqueueTelegram is called inside the monitor transaction, ensuring one
// notification per status transition and no duplicate on repeated failures.
func EnqueueTelegram(ctx context.Context, tx *sql.Tx, kind, msg string) error {
 category:=NotificationDown
 if kind=="UP" {category=NotificationUp}
 return enqueueNotificationAlert(ctx,tx,category,msg,time.Now().UTC().Format(time.RFC3339),false)
}
