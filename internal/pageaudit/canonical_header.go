package pageaudit

import (
 "net/http"
 "strings"
)

const maxHeaderCanonicals = 32

// HeaderCanonical retains the target and whether an explicit anchor changes
// the link context. Anchored links are not assumed to describe this page.
type HeaderCanonical struct {
 Href string
 Oversized bool
 Anchored bool
}

type HeaderCanonicalResult struct {
 Links []HeaderCanonical
 Count int
 Malformed bool
 Truncated bool
}

// ParseCanonicalLinks extracts canonical relations from Link response fields.
// Commas within URI references and quoted parameters are not separators.
// Malformed fields mark the result incomplete; valid earlier links survive.
func ParseCanonicalLinks(header http.Header) HeaderCanonicalResult {
 var result HeaderCanonicalResult
 for _, field := range header.Values("Link") {
  for rest := strings.TrimSpace(field); rest != ""; {
   if rest[0]==',' { rest=strings.TrimSpace(rest[1:]); continue }
   if rest[0]!='<' { result.Malformed=true; break }
   end:=strings.IndexByte(rest,'>')
   if end<0 { result.Malformed=true; break }
   href:=rest[1:end]
   if strings.ContainsAny(href,"<\r\n") { result.Malformed=true; break }
   rest=strings.TrimSpace(rest[end+1:])
   canonical,relSeen,anchored,valid:=false,false,false,true
   for rest!="" && rest[0]!=',' {
    if rest[0]!=';' { valid=false; break }
    rest=strings.TrimSpace(rest[1:])
    n:=0
    for n<len(rest) && linkTokenByte(rest[n]) {n++}
    if n==0 {valid=false;break}
    name:=strings.ToLower(rest[:n])
    rest=strings.TrimSpace(rest[n:])
    value:=""
    hasValue:=false
    if strings.HasPrefix(rest,"=") {
     hasValue=true
     rest=strings.TrimSpace(rest[1:])
     var ok bool
     value,rest,ok=readLinkParam(rest)
     if !ok {valid=false;break}
     rest=strings.TrimSpace(rest)
    }
    switch name {
    case "rel":
     if !hasValue {valid=false}
     if !relSeen {
      for _, token:=range strings.Fields(value) {
       if strings.EqualFold(token,"canonical"){canonical=true}
      }
      relSeen=true
     }
    case "anchor":
     if !hasValue {valid=false}
     anchored=true
    }
    if !valid {break}
   }
   if !valid {result.Malformed=true;break}
   if canonical {
    result.Count++
    if len(result.Links)<maxHeaderCanonicals {
     result.Links=append(result.Links,HeaderCanonical{Href:limitText(href,2048),Oversized:len(href)>2048,Anchored:anchored})
    }else{result.Truncated=true}
   }
  }
 }
 return result
}

func linkTokenByte(c byte) bool {
 return c>='a'&&c<='z'||c>='A'&&c<='Z'||c>='0'&&c<='9'||strings.ContainsRune("!#$%&'*+-.^_`|~",rune(c))
}

func readLinkParam(s string)(string,string,bool){
 if s=="" {return "",s,false}
 if s[0]!='"' {
  n:=0
  for n<len(s)&&linkTokenByte(s[n]){n++}
  return s[:n],s[n:],n>0
 }
 var b strings.Builder
 for i:=1;i<len(s);i++ {
  c:=s[i]
  if c=='"' {return b.String(),s[i+1:],true}
  if c=='\\' {
   i++
   if i>=len(s){break}
   c=s[i]
  }
  if c=='\r'||c=='\n'{return "",s,false}
  b.WriteByte(c)
 }
 return "",s,false
}
