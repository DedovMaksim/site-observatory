package sitemap

import "net/http"

// RedirectCodes describes observed HTTP redirects, including a rejected hop.
// A terminal redirect without Location is counted separately from the chain.
type RedirectCodes struct {
 Permanent, Temporary, SeeOther, Unknown int
 MovedPermanently, Found, TemporaryRedirect, PermanentRedirect int
 Mixed bool
 TerminalRedirect bool
 TerminalStatus int
}

func (p PageTrace) RedirectCodes() RedirectCodes {
 var d RedirectCodes
 for _,hop:=range p.Hops{
  switch hop.Status{
  case http.StatusMovedPermanently:
   d.MovedPermanently++;d.Permanent++
  case http.StatusFound:
   d.Found++;d.Temporary++
  case http.StatusSeeOther:
   d.SeeOther++;d.Temporary++
  case http.StatusTemporaryRedirect:
   d.TemporaryRedirect++;d.Temporary++
  case http.StatusPermanentRedirect:
   d.PermanentRedirect++;d.Permanent++
  default:
   d.Unknown++
  }
 }
 d.Mixed=d.Permanent>0&&d.Temporary>0
 switch p.Status{
 case http.StatusMovedPermanently,http.StatusFound,http.StatusSeeOther,http.StatusTemporaryRedirect,http.StatusPermanentRedirect:
  d.TerminalRedirect=true
  d.TerminalStatus=p.Status
 }
 return d
}
