package storage

import (
 "context"
 "database/sql"
)

// NotificationCategory identifies a message independently of its rendered text.
// Legacy rows were queued before categories existed; their contents are preserved.
type NotificationCategory string

const (
	NotificationLegacy NotificationCategory = "legacy"
	NotificationDown NotificationCategory = "down"
	NotificationUp NotificationCategory = "up"
	NotificationSlow NotificationCategory = "slow"
	NotificationDomain NotificationCategory = "domain"
	NotificationHosting NotificationCategory = "hosting"
	NotificationSitemap NotificationCategory = "sitemap"
	NotificationRobots NotificationCategory = "robots"
	NotificationPages NotificationCategory = "pages"
	NotificationDailyReport NotificationCategory = "daily_report"
)

// Additional notification settings are stored separately from credentials and
// the existing master, down and up flags to preserve the old settings contract.
type NotificationPreferences struct {
	Slow, Domain, Hosting, Sitemap, Robots, Pages, DailyReport bool
}

func migrateNotificationPreferences(tx *sql.Tx) error {
	if _, err := tx.Exec(`
		CREATE TABLE IF NOT EXISTS notification_preferences (
			id INTEGER PRIMARY KEY CHECK(id=1),
			slow INTEGER NOT NULL DEFAULT 1 CHECK(slow IN (0,1)),
			domain INTEGER NOT NULL DEFAULT 1 CHECK(domain IN (0,1)),
			hosting INTEGER NOT NULL DEFAULT 1 CHECK(hosting IN (0,1)),
			sitemap INTEGER NOT NULL DEFAULT 1 CHECK(sitemap IN (0,1)),
			robots INTEGER NOT NULL DEFAULT 1 CHECK(robots IN (0,1)),
			pages INTEGER NOT NULL DEFAULT 1 CHECK(pages IN (0,1)),
			daily_report INTEGER NOT NULL DEFAULT 1 CHECK(daily_report IN (0,1))
		);
		INSERT OR IGNORE INTO notification_preferences(id) VALUES(1);
	`); err != nil {
		return err
	}
	var columns int
	if err := tx.QueryRow(`SELECT count(*) FROM pragma_table_info('telegram_outbox') WHERE name='category'`).Scan(&columns); err != nil {
		return err
	}
	if columns == 0 {
		_, err := tx.Exec(`ALTER TABLE telegram_outbox ADD COLUMN category TEXT NOT NULL DEFAULT 'legacy'`)
		return err
	}
	return nil
}

func (d *DB) GetNotificationPreferences() (NotificationPreferences, error) {
	var p NotificationPreferences
	err := d.QueryRow(`SELECT slow, domain, hosting, sitemap, robots, pages, daily_report
		FROM notification_preferences WHERE id=1`).Scan(&p.Slow, &p.Domain, &p.Hosting, &p.Sitemap, &p.Robots, &p.Pages, &p.DailyReport)
	return p, err
}

type notificationSettingsWriter interface {
 Exec(string,...any)(sql.Result,error)
}

func (d *DB) SaveNotificationPreferences(p NotificationPreferences) error {
 return saveNotificationPreferences(d.DB,p)
}

func saveNotificationPreferences(w notificationSettingsWriter,p NotificationPreferences) error {
	_, err := w.Exec(`UPDATE notification_preferences SET slow=?, domain=?, hosting=?, sitemap=?, robots=?, pages=?, daily_report=? WHERE id=1`,
		p.Slow, p.Domain, p.Hosting, p.Sitemap, p.Robots, p.Pages, p.DailyReport)
	return err
}

// The same transaction controls both the master and category switches.
// Unknown categories are never accepted as new notifications.
const notificationReadyFrom = ` FROM telegram_settings s CROSS JOIN notification_preferences p
 WHERE s.id=1 AND p.id=1 AND s.enabled=1 AND
 CASE ?
 WHEN 'down' THEN s.notify_down
 WHEN 'up' THEN s.notify_up
 WHEN 'slow' THEN p.slow
 WHEN 'domain' THEN p.domain
 WHEN 'hosting' THEN p.hosting
 WHEN 'sitemap' THEN p.sitemap
 WHEN 'robots' THEN p.robots
 WHEN 'pages' THEN p.pages
 WHEN 'daily_report' THEN p.daily_report
 ELSE 0 END=1 AND (?=0 OR (s.chat_id<>'' AND s.token_ciphertext<>''))`

func notificationReady(ctx context.Context, tx *sql.Tx, category NotificationCategory, requireDirect bool) (bool, error) {
 var n int
 err:=tx.QueryRowContext(ctx,`SELECT COUNT(*)`+notificationReadyFrom,category,requireDirect).Scan(&n)
 return n==1,err
}

// Return whether a message was actually queued (needed by page alert state).
func enqueueNotification(ctx context.Context, tx *sql.Tx, category NotificationCategory, message, stamp string, requireDirect bool) (bool,error) {
 res,err:=tx.ExecContext(ctx,`INSERT INTO telegram_outbox(category,message,next_attempt_at) SELECT ?,?,?`+notificationReadyFrom,category,message,stamp,category,requireDirect)
 if err!=nil{return false,err}
 n,err:=res.RowsAffected()
 return n==1,err
}

func enqueueNotificationAlert(ctx context.Context, tx *sql.Tx, category NotificationCategory, message, stamp string, requireDirect bool) error {
 _,err:=enqueueNotification(ctx,tx,category,message,stamp,requireDirect)
 return err
}

// SaveTelegramPreferences commits credentials and all switches atomically.
func (d *DB) SaveTelegramPreferences(s TelegramSettings,p NotificationPreferences) error {
 tx,err:=d.Begin()
 if err!=nil{return err}
 defer tx.Rollback()
 if err=saveTelegramSettings(tx,s);err!=nil{return err}
 if err=saveNotificationPreferences(tx,p);err!=nil{return err}
 return tx.Commit()
}
