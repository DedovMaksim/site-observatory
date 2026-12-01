package monitor

import (
	"context"
	"errors"
	"net"
	"reflect"
	"testing"
	"time"
)

func TestInterleaveIPs(t *testing.T) {
	ips := []net.IP{net.ParseIP("2001:db8::1"),net.ParseIP("2001:db8::2"),net.ParseIP("192.0.2.1"),net.ParseIP("192.0.2.2")}
	var got []string
	for _, ip := range interleaveIPs(ips) { got = append(got, ip.String()) }
	want := []string{"2001:db8::1","192.0.2.1","2001:db8::2","192.0.2.2"}
	if !reflect.DeepEqual(got,want) { t.Fatalf("got %v want %v",got,want) }
}

func TestDialResolvedFallback(t *testing.T) {
	ctx,cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	ips := []net.IP{net.ParseIP("2001:db8::1"),net.ParseIP("2001:db8::2"),net.ParseIP("192.0.2.1")}
	var tried []string
	a,b := net.Pipe(); defer b.Close()
	conn,err := dialResolved(ctx,"tcp","443",ips,func(attempt context.Context, network,address string)(net.Conn,error){
		tried=append(tried,address)
		if len(tried)==1 {
			deadline,ok:=attempt.Deadline()
			if !ok||time.Until(deadline)>time.Second { t.Fatal("first attempt exceeds fallback budget") }
			return nil,errors.New("network is unreachable")
		}
		return a,nil
	})
	if err!=nil {t.Fatal(err)}
	defer conn.Close()
	if !reflect.DeepEqual(tried,[]string{"[2001:db8::1]:443","192.0.2.1:443"}){t.Fatal(tried)}
}

func TestDialResolvedCancellation(t *testing.T) {
	ctx,cancel:=context.WithCancel(context.Background())
	cancel()
	_,err:=dialResolved(ctx,"tcp","80",[]net.IP{net.ParseIP("192.0.2.1")},func(context.Context,string,string)(net.Conn,error){t.Fatal("dial after cancellation");return nil,nil})
	if !errors.Is(err,context.Canceled){t.Fatal(err)}
}
