package web

import "testing"

func TestPageCoverage(t *testing.T){
 for _,tt:=range []struct{total,checked,known int; want [4]int}{
 {351,351,295,[4]int{295,56,56,0}},
 {351,300,295,[4]int{295,56,5,51}},
 {0,0,0,[4]int{}},
 {10,12,11,[4]int{10,0,0,0}},
 {10,5,8,[4]int{5,5,0,5}},
 }{
 a,b,c,d:=pageCoverage(tt.total,tt.checked,tt.known)
 if got:=[4]int{a,b,c,d};got!=tt.want{t.Errorf("coverage(%d,%d,%d) = %v, want %v",tt.total,tt.checked,tt.known,got,tt.want)}
 }
}
