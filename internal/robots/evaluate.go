package robots

// Decision describes access for crawling only, not indexing.
type Decision struct {
 Status string
 Matched bool
 Rule Rule
 Specificity int
 Incomplete bool
}

// Evaluator compiles selected rules once for reuse across many URLs.
type Evaluator struct {
 rules []CompiledRule
 incomplete bool
}

func (s RuleSet) Evaluator(agent string) Evaluator {
 e:=Evaluator{incomplete:s.Incomplete}
 for _,rule:=range s.RulesFor(agent){
  compiled,ok:=CompileRule(rule)
  if !ok{e.incomplete=true;continue}
  e.rules=append(e.rules,compiled)
 }
 return e
}

// Evaluate applies the longest matching normalized pattern, preferring
// Allow on equal specificity. Incomplete inputs cannot establish access.
func (e Evaluator) Evaluate(rawURL string) Decision {
 d:=Decision{Status:"unknown",Incomplete:e.incomplete}
 path,ok:=URLPathQuery(rawURL)
 if !ok{d.Incomplete=true;return d}
 for _,r:=range e.rules{
  if !r.Matches(path){continue}
  if !d.Matched||r.Specificity>d.Specificity||(r.Specificity==d.Specificity&&r.Rule.Allow&&!d.Rule.Allow){
   d.Matched=true
   d.Rule=r.Rule
   d.Specificity=r.Specificity
  }
 }
 if d.Incomplete{return d}
 d.Status="allowed"
 if d.Matched&&!d.Rule.Allow{d.Status="blocked"}
 return d
}
