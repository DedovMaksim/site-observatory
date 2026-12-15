package pageaudit

import "strings"

// MetaRobotsResult keeps HTML observations separate from HTTP headers.
// Out-of-head declarations are counted independently rather than silently
// treated as equivalent to head metadata.
type MetaRobotsResult struct {
 All, Googlebot, Yandex RobotsRules
 OutsideAll, OutsideGooglebot, OutsideYandex RobotsRules
 Count, OutsideHead, Empty int
 Incomplete bool
}

func (m *MetaRobotsResult) add(name,content string,inHead bool){
 var rules *RobotsRules
 switch name{
 case "robots":
  if inHead{rules=&m.All}else{rules=&m.OutsideAll}
 case "googlebot":
  if inHead{rules=&m.Googlebot}else{rules=&m.OutsideGooglebot}
 case "yandex","yandexbot":
  if inHead{rules=&m.Yandex}else{rules=&m.OutsideYandex}
 default:return
 }
 m.Count++
 if !inHead{m.OutsideHead++}
 if strings.TrimSpace(content)==""{m.Empty++;return}
 for _,part:=range strings.Split(strings.ToLower(content),","){
  part=strings.TrimSpace(part)
  if strings.Contains(part,":"){
   name,_,_:=strings.Cut(part,":")
   switch strings.TrimSpace(name){
   case "max-snippet","max-image-preview","max-video-preview":continue
   case "unavailable_after":
    // Dates may contain commas, so the remaining tokens are uncertain.
    m.Incomplete=true
    return
   default:
    // A meta content value cannot change the user-agent scope.
    m.Incomplete=true
    continue
   }
  }
  for _,token:=range strings.Fields(part){
   switch token{
   case "index":rules.Index=true
   case "noindex":rules.Noindex=true
   case "follow":rules.Follow=true
   case "nofollow":rules.Nofollow=true
   case "none":rules.Noindex=true;rules.Nofollow=true
   case "all":rules.Index=true;rules.Follow=true
   }
  }
 }
}
