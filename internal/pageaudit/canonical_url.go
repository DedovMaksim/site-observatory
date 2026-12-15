package pageaudit

import (
 "errors"
 "net"
 "net/url"
 "strconv"
 "strings"
 "unicode"
)

var errCanonicalURL = errors.New("invalid or unsupported canonical URL")

// CanonicalURL is a conservative comparison key, not a fetch target.
// Path case, trailing slash, query ordering and reserved escapes are retained.
type CanonicalURL struct {
 URL string
 Host string
 Scheme string
 Relative bool
 Fragment bool
}

func parseCanonicalReference(raw string) (*url.URL,error) {
 if raw=="" || len(raw)>2048 || strings.Contains(raw,"\\") || strings.IndexFunc(raw,func(r rune)bool{return unicode.IsControl(r)||unicode.IsSpace(r)})>=0 {
  return nil,errCanonicalURL
 }
 u,err:=url.Parse(raw)
 if err!=nil || u.Opaque!="" || u.User!=nil {return nil,errCanonicalURL}
 if _,err=url.QueryUnescape(u.RawQuery);err!=nil{return nil,errCanonicalURL}
 return u,nil
}

func normalizedHTTPURL(u *url.URL)(CanonicalURL,error){
 scheme:=strings.ToLower(u.Scheme)
 host:=strings.ToLower(u.Hostname())
 if (scheme!="http"&&scheme!="https")||host==""||u.User!=nil||u.Opaque!=""||strings.HasSuffix(u.Host,":") {return CanonicalURL{},errCanonicalURL}
 // Avoid guessing IDNA equivalence or accepting malformed host names.
 if strings.IndexFunc(host,func(r rune)bool{return r>127||unicode.IsControl(r)||unicode.IsSpace(r)})>=0 || strings.ContainsAny(host,"%/\\?#") {return CanonicalURL{},errCanonicalURL}
 if strings.Contains(host,":") && net.ParseIP(host)==nil {return CanonicalURL{},errCanonicalURL}
 port:=u.Port()
 if port!="" {
  n,err:=strconv.Atoi(port)
  if err!=nil||n<1||n>65535{return CanonicalURL{},errCanonicalURL}
  port=strconv.Itoa(n)
 }
 if (scheme=="http"&&port=="80")||(scheme=="https"&&port=="443"){port=""}
 authority:=host
 if strings.Contains(host,":"){authority="["+host+"]"}
 if port!=""{authority=net.JoinHostPort(host,port)}
 path:=u.EscapedPath()
 if path==""{path="/"}
 key:=scheme+"://"+authority+normalizeEscapeCase(path)
 if u.ForceQuery||u.RawQuery!=""{key+="?"+normalizeEscapeCase(u.RawQuery)}
 if len(key)>8192{return CanonicalURL{},errCanonicalURL}
 return CanonicalURL{URL:key,Host:host,Scheme:scheme,Fragment:u.Fragment!=""},nil
}

// ResolveCanonical resolves HTML links against the first HTML base href,
// or HTTP Link targets against the response URL (pass an empty htmlBase).
// Callers must supply the actual response URL, not a pre-redirect sitemap URL.
// Invalid bases affect relative references only. No network access occurs.
func ResolveCanonical(responseURL,htmlBase,href string)(CanonicalURL,error){
 page,err:=parseCanonicalReference(responseURL)
 if err!=nil{return CanonicalURL{},err}
 if _,err=normalizedHTTPURL(page);err!=nil{return CanonicalURL{},err}
 target,err:=parseCanonicalReference(strings.TrimSpace(href))
 if err!=nil{return CanonicalURL{},err}
 relative:=!target.IsAbs()
 base:=page
 if relative && htmlBase!=""{
  b,e:=parseCanonicalReference(strings.TrimSpace(htmlBase))
  if e!=nil{return CanonicalURL{},e}
  base=page.ResolveReference(b)
  if _,e=normalizedHTTPURL(base);e!=nil{return CanonicalURL{},e}
 }
 if relative {target=base.ResolveReference(target)}
 result,err:=normalizedHTTPURL(target)
 if err!=nil{return CanonicalURL{},err}
 result.Relative=relative
 result.Fragment=strings.Contains(href,"#")
 return result,nil
}

// NormalizePageURL produces the same comparison key for a fetched URL.
func NormalizePageURL(raw string)(CanonicalURL,error){
 u,err:=parseCanonicalReference(raw)
 if err!=nil{return CanonicalURL{},err}
 return normalizedHTTPURL(u)
}

func normalizeEscapeCase(s string)string{
 var b strings.Builder
 b.Grow(len(s))
 for i:=0;i<len(s);i++{
  if s[i]=='%'&&i+2<len(s)&&isHex(s[i+1])&&isHex(s[i+2]){
   b.WriteByte('%')
   b.WriteString(strings.ToUpper(s[i+1:i+3]))
   i+=2
  }else{b.WriteByte(s[i])}
 }
 return b.String()
}

func isHex(c byte)bool{return c>='0'&&c<='9'||c>='a'&&c<='f'||c>='A'&&c<='F'}
