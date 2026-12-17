package storage

import "database/sql"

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

func (d *DB) SaveNotificationPreferences(p NotificationPreferences) error {
	_, err := d.Exec(`UPDATE notification_preferences SET slow=?, domain=?, hosting=?, sitemap=?, robots=?, pages=?, daily_report=? WHERE id=1`,
		p.Slow, p.Domain, p.Hosting, p.Sitemap, p.Robots, p.Pages, p.DailyReport)
	return err
}
