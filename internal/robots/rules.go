package robots

import (
 "bufio"
 "strings"
 "unicode/utf8"
)

// Rule is a path pattern declared for a group of crawler product tokens.
// Empty rules are ignored for matching but still delimit agent groups.
type Rule struct {
 Allow bool
 Pattern string
}

type RuleGroup struct {
 Agents []string
 Rules []Rule
}

type RuleSet struct {
 Groups []RuleGroup
 Incomplete bool
}

// ParseRules is independent of Parse, which remains the legacy change monitor.
// This parser retains groups for subsequent per-URL matching.
func ParseRules(source string) RuleSet {
 const maxBytes=512<<10
 var out RuleSet
 if len(source)>maxBytes||!utf8.ValidString(source){out.Incomplete=true;return out}
 source=strings.TrimPrefix(source,"\uFEFF")
 if strings.HasPrefix(strings.TrimSpace(source),"<"){out.Incomplete=true;return out}
 source=strings.ReplaceAll(strings.ReplaceAll(source,"\r\n","\n"),"\r","\n")
 scanner:=bufio.NewScanner(strings.NewReader(source))
 scanner.Buffer(make([]byte,4096),maxBytes+1)
 var group RuleGroup
 hasRules:=false
 flush:=func(){
  if len(group.Agents)>0{out.Groups=append(out.Groups,group)}
  group=RuleGroup{}
  hasRules=false
 }
 for scanner.Scan(){
  line,_,_:=strings.Cut(scanner.Text(),"#")
  key,value,ok:=strings.Cut(line,":")
  if !ok{continue}
  key=strings.ToLower(strings.TrimSpace(key))
  value=strings.TrimSpace(value)
  switch key{
  case "user-agent":
   if hasRules{flush()}
   if validProductToken(value){group.Agents=append(group.Agents,strings.ToLower(value))}
  case "allow","disallow":
   if len(group.Agents)==0{continue}
   hasRules=true
   if value==""{continue}
   if !strings.HasPrefix(value,"/"){continue}
   group.Rules=append(group.Rules,Rule{Allow:key=="allow",Pattern:value})
  }
 }
 flush()
 if scanner.Err()!=nil{out.Incomplete=true}
 return out
}

func validProductToken(value string)bool{
 if value=="*"{return true}
 if value==""{return false}
 for _,r:=range value{
  if !(r>='a'&&r<='z'||r>='A'&&r<='Z'||r=='-'||r=='_'){return false}
 }
 return true
}

// RulesFor selects exact product-token groups, combining repeated groups.
// Wildcard groups are used only when no specific group matches.
// It returns a fresh slice and does not mutate the parsed rule set.
func (s RuleSet) RulesFor(agent string) []Rule {
 agent=strings.ToLower(strings.TrimSpace(agent))
 var specific,fallback []Rule
 matched:=false
 for _,g:=range s.Groups{
  exact,wild:=false,false
  for _,a:=range g.Agents{
   if a==agent&&agent!="*"{exact=true}
   if a=="*"{wild=true}
  }
  if exact{matched=true;specific=append(specific,g.Rules...)}
  if wild{fallback=append(fallback,g.Rules...)}
 }
 if matched{return specific}
 return fallback
}
