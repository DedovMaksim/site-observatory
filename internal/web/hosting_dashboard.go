package web

import (
 "net/http"
 "database/sql"
 "errors"
 "os"
 "time"

 "example.com/site-observatory/internal/storage"
)

func hostingProviderName(provider string) string {
	switch provider {
	case "beget":
		return "Beget"
	case "spaceweb":
		return "SpaceWeb"
	case "reg.ru":
		return "REG.RU"
	case "timeweb":
		return "Timeweb"
	case "firstvds":
		return "FirstVDS"
	case "machost":
		return "MacHost"
	case "hostland":
		return "Hostland"
	default:
		return provider
	}
}

type hostingSummary struct {
 Account storage.HostingAccount
 Services, Sites int
 ManualDate string
 ManualDays int
 Billing storage.HostingBilling
 BlockDate string
 APIState string
 Attention bool
}

func (s *Server) hostingDashboard(w http.ResponseWriter, r *http.Request) {
 accounts, err := s.DB.HostingAccounts()
 if err != nil { http.Error(w, "Не удалось загрузить аккаунты хостингов", 500); return }
 services, err := s.DB.HostingServices()
 if err != nil { http.Error(w, "Не удалось загрузить услуги хостингов", 500); return }
 zone := os.Getenv("APP_TIMEZONE")
 if zone == "" { zone = "Europe/Moscow" }
 loc, err := time.LoadLocation(zone)
 if err != nil { loc = time.UTC }
 now := time.Now().In(loc)
 v := view{Title:"Хостинги", HostingAccounts:accounts, HostingServiceCount:len(services)}
 if err = s.DB.QueryRow("SELECT COUNT(DISTINCT monitor_id) FROM monitor_hosting").Scan(&v.HostingSiteCount); err != nil { http.Error(w,"Не удалось загрузить связи хостингов",500); return }
 for _, a := range accounts {
  row := hostingSummary{Account:a, APIState:"Ручной режим"}
  for _, binding := range services {
   if binding.Account.ID != a.ID { continue }
   row.Services++
   service := binding.Service
   service.Calculate(now)
   if service.HasDate && (row.ManualDate == "" || service.ManualExpiry < row.ManualDate) {
    row.ManualDate, row.ManualDays = service.ManualExpiry, service.DaysLeft
   }
  }
  if err = s.DB.QueryRow("SELECT COUNT(DISTINCT m.monitor_id) FROM monitor_hosting m JOIN hosting_services s ON s.id=m.service_id WHERE s.account_id=?",a.ID).Scan(&row.Sites); err != nil { http.Error(w,"Не удалось загрузить связи хостинга",500); return }
  if a.Provider == "spaceweb" {
   var sw storage.SpaceWebBilling
   sw, err = s.DB.SpaceWebBilling(a.ID)
   row.Billing, row.BlockDate = sw.HostingBilling, sw.BlockDate
  } else if a.Provider == "beget" {
   row.Billing, err = s.DB.HostingBilling(a.ID)
  } else { err = nil }
  if err != nil && !errors.Is(err,sql.ErrNoRows) { http.Error(w,"Не удалось загрузить финансовые данные",500); return }
  if row.ManualDate != "" && row.ManualDays <= 30 { row.Attention = true }
  if row.Billing.Connected {
   checked, parseErr := time.Parse(time.RFC3339,row.Billing.CheckedAt)
   switch {
   case row.Billing.LastError != "": row.APIState = "Ошибка синхронизации"; row.Attention = true
   case parseErr != nil || now.Sub(checked)>36*time.Hour: row.APIState = "Данные устарели"; row.Attention = true
   default:
    row.APIState = "Подключён"
    if row.Billing.Days <= 30 { row.Attention = true }
   }
  }
  if row.Attention { v.HostingAttentionCount++ }
  v.HostingSummary = append(v.HostingSummary,row)
 }
 s.render(w,r,"hosting-dashboard.html",v)
}
