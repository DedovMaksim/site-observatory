package monitor

import (
	"crypto/tls"
	"net"
	"net/http/httptrace"
	"sync"
	"time"

	"example.com/site-observatory/internal/storage"
)

// Callbacks may run concurrently, including after a cancelled request.
type requestTiming struct {
	mu sync.Mutex
	start time.Time
	dns,tcp,tls time.Duration
	dnsSeen,tcpSeen,tlsSeen bool
	tlsStart time.Time
	ttfb *int64
	ip string
	redirects int
}

func (t *requestTiming) addDNS(d time.Duration) {t.mu.Lock();defer t.mu.Unlock();t.dns+=d;t.dnsSeen=true}
func (t *requestTiming) addTCP(d time.Duration) {t.mu.Lock();defer t.mu.Unlock();t.tcp+=d;t.tcpSeen=true}
func (t *requestTiming) redirect() {t.mu.Lock();defer t.mu.Unlock();t.redirects++;t.ttfb=nil;t.ip=""}
func (t *requestTiming) hooks() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		TLSHandshakeStart:func(){t.mu.Lock();defer t.mu.Unlock();t.tlsStart=time.Now()},
		TLSHandshakeDone:func(_ tls.ConnectionState,_ error){t.mu.Lock();defer t.mu.Unlock();if !t.tlsStart.IsZero(){t.tls+=time.Since(t.tlsStart);t.tlsSeen=true;t.tlsStart=time.Time{}}},
		GotConn:func(info httptrace.GotConnInfo){t.mu.Lock();defer t.mu.Unlock();host,_,err:=net.SplitHostPort(info.Conn.RemoteAddr().String());if err==nil{t.ip=host}},
		GotFirstResponseByte:func(){t.mu.Lock();defer t.mu.Unlock();v:=time.Since(t.start).Milliseconds();t.ttfb=&v},
	}
}
func milliseconds(d time.Duration, seen bool)*int64{if !seen{return nil};v:=d.Milliseconds();return &v}
func (t *requestTiming) snapshot()*storage.CheckTiming{
	t.mu.Lock();defer t.mu.Unlock()
	var first *int64
	if t.ttfb!=nil{v:=*t.ttfb;first=&v}
	return &storage.CheckTiming{DNSMS:milliseconds(t.dns,t.dnsSeen),TCPMS:milliseconds(t.tcp,t.tcpSeen),TLSMS:milliseconds(t.tls,t.tlsSeen),TTFBMS:first,RemoteIP:t.ip,Redirects:t.redirects}
}
