package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestNotificationPreferencesPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defaults := NotificationPreferences{Slow:true, Domain:true, Hosting:true, Sitemap:true, Robots:true, Pages:true, DailyReport:true}
	if got, err := db.GetNotificationPreferences(); err != nil || got != defaults {
		db.Close()
		t.Fatalf("defaults: %+v %v", got, err)
	}
	want := NotificationPreferences{Domain:true, Robots:true}
	if err := db.SaveNotificationPreferences(want); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if got, err := db.GetNotificationPreferences(); err != nil || got != want {
		t.Fatalf("reopened settings: %+v %v", got, err)
	}
}

func TestNotificationPreferencesLegacyMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = raw.Exec(`
		CREATE TABLE telegram_settings (
			id INTEGER PRIMARY KEY CHECK(id=1),
			enabled INTEGER NOT NULL DEFAULT 0,
			notify_down INTEGER NOT NULL DEFAULT 1,
			notify_up INTEGER NOT NULL DEFAULT 1,
			chat_id TEXT NOT NULL DEFAULT '',
			token_ciphertext TEXT NOT NULL DEFAULT ''
		);
		INSERT INTO telegram_settings VALUES(1,1,0,1,'123','cipher');
		CREATE TABLE telegram_outbox (
			id INTEGER PRIMARY KEY,
			message TEXT NOT NULL,
			attempts INTEGER NOT NULL DEFAULT 0,
			next_attempt_at TEXT NOT NULL
		);
		INSERT INTO telegram_outbox VALUES(42,'old message',3,'2020-01-01T00:00:00Z');
	`)
	raw.Close()
	if err != nil {
		t.Fatal(err)
	}
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.MigrateTelegram(); err != nil {
		t.Fatal(err)
	}
	want := TelegramSettings{Enabled:true, NotifyDown:false, NotifyUp:true, ChatID:"123", EncryptedToken:"cipher"}
	if got, err := db.GetTelegram(); err != nil || got != want {
		t.Fatalf("existing Telegram settings: %+v %v", got, err)
	}
	if got, err := db.GetNotificationPreferences(); err != nil || !got.Slow || !got.Domain || !got.Hosting || !got.Sitemap || !got.Robots || !got.Pages || !got.DailyReport {
		t.Fatalf("new defaults: %+v %v", got, err)
	}
	got, err := db.NextTelegramMessage(context.Background())
	if err != nil || got.ID != 42 || got.Text != "old message" || got.Attempts != 3 || got.Category != NotificationLegacy {
		t.Fatalf("existing queue: %+v %v", got, err)
	}
	var at string
	if err := db.QueryRow("SELECT next_attempt_at FROM telegram_outbox WHERE id=42").Scan(&at); err != nil || at != "2020-01-01T00:00:00Z" {
		t.Fatalf("retry timestamp: %q %v", at, err)
	}
}

func TestSaveTelegramPreferencesAtomic(t *testing.T) {
 db,err:=Open(filepath.Join(t.TempDir(),"test.db"));if err!=nil{t.Fatal(err)}
 defer db.Close()
 old:=TelegramSettings{Enabled:true,NotifyDown:true,ChatID:"123",EncryptedToken:"cipher"}
 prefs:=NotificationPreferences{Slow:true,Domain:true}
 if err=db.SaveTelegramPreferences(old,prefs);err!=nil{t.Fatal(err)}
 if _,err=db.Exec("CREATE TRIGGER reject_preferences BEFORE UPDATE ON notification_preferences BEGIN SELECT RAISE(ABORT,'test failure'); END");err!=nil{t.Fatal(err)}
 if err=db.SaveTelegramPreferences(TelegramSettings{},NotificationPreferences{});err==nil{t.Fatal("expected write error")}
 if got,e:=db.GetTelegram();e!=nil||got!=old{t.Fatalf("partial telegram write: %+v %v",got,e)}
 if got,e:=db.GetNotificationPreferences();e!=nil||got!=prefs{t.Fatalf("partial preference write: %+v %v",got,e)}
}
