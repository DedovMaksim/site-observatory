package hostingwatch

import (
 "net/url"
 "strings"
 "example.com/site-observatory/internal/storage"
)

type Match struct{
 ID int64
 Name,Host string
 Linked,OtherHosting bool
}

// Exact host or explicit www alias only; never match arbitrary subdomains.
func normalizedHost(h string)string{
 return strings.TrimPrefix(strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h),".")),"www.")
}
func MatchDomains(domains []string,monitors []storage.Monitor)[]Match{
 known:=map[string]bool{}
 for _,d:=range domains{h:=normalizedHost(d);if h!=""{known[h]=true}}
 out:=[]Match{}
 for _,m:=range monitors{
  u,e:=url.Parse(m.URL);if e!=nil||u.Hostname()==""||u.User!=nil||(u.Scheme!="http"&&u.Scheme!="https"){continue}
  if known[normalizedHost(u.Hostname())]{out=append(out,Match{ID:m.ID,Name:m.Name,Host:u.Hostname()})}
 }
 return out
}
