package web

import "net/http"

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

func (s *Server) hostingDashboard(w http.ResponseWriter, r *http.Request) {
	accounts, err := s.DB.HostingAccounts()
	if err != nil {
		http.Error(w, "Не удалось загрузить аккаунты хостингов", http.StatusInternalServerError)
		return
	}
	s.render(w, r, "hosting-dashboard.html", view{Title: "Хостинги", HostingAccounts: accounts})
}
