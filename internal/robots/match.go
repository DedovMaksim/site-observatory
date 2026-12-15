package robots

import (
 "net/url"
 "regexp"
 "strings"
)

// CompiledRule matches a path and query, not a host or fragment.
type CompiledRule struct {
 Rule Rule
 Specificity int
 re *regexp.Regexp
}

// CompileRule normalizes percent escapes without treating encoded reserved
// characters as literal URL delimiters or wildcard operators.
func CompileRule(rule Rule)(CompiledRule,bool){
 p:=rule.Pattern
 if p==""||p[0]!='/'||len(p)>8192{return CompiledRule{},false}
 end:=strings.HasSuffix(p,"$")
 if end{p=p[:len(p)-1]}
 normalized,ok:=normalizeRobotsOctets(p)
 if !ok{return CompiledRule{},false}
 var b strings.Builder
 b.WriteString("^")
 for i,part:=range strings.Split(normalized,"*"){
  if i>0{b.WriteString(".*")}
  b.WriteString(regexp.QuoteMeta(part))
 }
 if end{b.WriteString("$")}
 re,err:=regexp.Compile(b.String())
 if err!=nil{return CompiledRule{},false}
 return CompiledRule{Rule:rule,Specificity:len(normalized),re:re},true
}

// URLPathQuery preserves path case, query ordering and encoded separators.
func URLPathQuery(raw string)(string,bool){
 if len(raw)>8192{return "",false}
 u,err:=url.Parse(raw)
 if err!=nil||u.Hostname()==""||u.User!=nil||(u.Scheme!="http"&&u.Scheme!="https"){return "",false}
 p:=u.EscapedPath()
 if p==""{p="/"}
 if u.RawQuery!=""||u.ForceQuery{p+="?"+u.RawQuery}
 return normalizeRobotsOctets(p)
}

func (r CompiledRule) Matches(pathQuery string)bool{
 return r.re!=nil&&r.re.MatchString(pathQuery)
}

func normalizeRobotsOctets(raw string)(string,bool){
 const hex="0123456789ABCDEF"
 var b strings.Builder
 for i:=0;i<len(raw);i++{
  c:=raw[i]
  if c=='%'{
   if i+2>=len(raw){return "",false}
   hi,lo:=hexValue(raw[i+1]),hexValue(raw[i+2])
   if hi<0||lo<0{return "",false}
   c=byte(hi*16+lo)
   if unreserved(c){b.WriteByte(c)}else{b.WriteByte('%');b.WriteByte(hex[c>>4]);b.WriteByte(hex[c&15])}
   i+=2
  }else if c>=128||c<=32||c==127{
   b.WriteByte('%');b.WriteByte(hex[c>>4]);b.WriteByte(hex[c&15])
  }else{b.WriteByte(c)}
 }
 return b.String(),true
}

func unreserved(c byte)bool{
 return c>='a'&&c<='z'||c>='A'&&c<='Z'||c>='0'&&c<='9'||strings.ContainsRune("-._~",rune(c))
}

func hexValue(c byte)int{
 switch{
 case c>='0'&&c<='9':return int(c-'0')
 case c>='a'&&c<='f':return int(c-'a')+10
 case c>='A'&&c<='F':return int(c-'A')+10
 }
 return -1
}
