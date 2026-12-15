package pageaudit

import (
 "net/http"
 "strings"
)

// RobotsRules records explicit declarations, not a search engine index verdict.
type RobotsRules struct {
 Index, Noindex, Follow, Nofollow bool
}

type HeaderRobots struct {
 All, Googlebot, Yandex RobotsRules
 Present, Incomplete bool
}

// ParseHeaderRobots handles comma-separated index/follow directives and
// user-agent scopes. Each separate header field starts with global scope.
// Unsupported agents are kept isolated from the three supported scopes.
func ParseHeaderRobots(header http.Header) HeaderRobots {
 var out HeaderRobots
 for _,field:=range header.Values("X-Robots-Tag"){
  out.Present=true
  scope:="*"
  // Date-valued directives can contain commas. Do not interpret the rest
  // of such a field as independent index directives without a full parser.
  for _,part:=range strings.Split(field,","){
   part=strings.ToLower(strings.TrimSpace(part))
   if part==""{continue}
   if name,value,ok:=strings.Cut(part,":");ok{
    name=strings.TrimSpace(name)
    switch name{
    case "unavailable_after":
     out.Incomplete=true
    case "max-snippet","max-image-preview","max-video-preview":
     continue
    default:
     if !validRobotsAgent(name){out.Incomplete=true;scope="";continue}
     scope=name
     part=strings.TrimSpace(value)
     if param,_,hasParam:=strings.Cut(part,":");hasParam{
      switch strings.TrimSpace(param){
      case "unavailable_after":
       out.Incomplete=true
      case "max-snippet","max-image-preview","max-video-preview":
       continue
      default:
       out.Incomplete=true
       continue
      }
      break
     }
    }
    if name=="unavailable_after"{break}
   }
   var rules *RobotsRules
   switch scope{
   case "*":rules=&out.All
   case "googlebot":rules=&out.Googlebot
   case "yandex","yandexbot":rules=&out.Yandex
   default:continue
   }
   rules.addTokens(part)
  }
 }
 return out
}

func validRobotsAgent(s string)bool{
 if s=="*"{return true}
 if s==""{return false}
 for _,r:=range s{
  if !(r>='a'&&r<='z'||r>='0'&&r<='9'||r=='-'||r=='_'){return false}
 }
 return true
}

func (r RobotsRules) Merge(other RobotsRules)RobotsRules{
 return RobotsRules{Index:r.Index||other.Index,Noindex:r.Noindex||other.Noindex,Follow:r.Follow||other.Follow,Nofollow:r.Nofollow||other.Nofollow}
}

 // addTokens is shared by HTML and HTTP so exact directive matching stays consistent.
func (r *RobotsRules) addTokens(part string){
 for _,token:=range strings.Fields(part){
  switch token{
  case "index":r.Index=true
  case "noindex":r.Noindex=true
  case "follow":r.Follow=true
  case "nofollow":r.Nofollow=true
  case "none":r.Noindex=true;r.Nofollow=true
  case "all":r.Index=true;r.Follow=true
  }
 }
}
