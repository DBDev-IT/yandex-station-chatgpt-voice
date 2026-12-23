// Mini 2: select one Xray HTTP inbound per new TCP connection.
// Only public search metadata is probed. No account data or media URLs.
package main

import (
 "bytes"
 "crypto/tls"
 "crypto/x509"
 "encoding/json"
 "flag"
 "fmt"
 "io"
 "log"
 "net"
 "net/http"
 "net/url"
 "os"
 "os/signal"
 "sort"
 "sync/atomic"
 "syscall"
 "time"
)

const base=28411
const count=6
const limit=4<<20
var current atomic.Int32
var roots *x509.CertPool
var wake=make(chan os.Signal,1)
func addr(i int)string{return fmt.Sprintf("127.0.0.1:%d",base+i)}
func valid(r io.Reader)bool{
 var obj struct{Contents map[string]json.RawMessage `json:"contents"`; Error json.RawMessage `json:"error"`}
 b,err:=io.ReadAll(io.LimitReader(r,limit+1))
 return err==nil && len(b)<=limit && json.Unmarshal(b,&obj)==nil && len(obj.Contents)>0 && len(obj.Error)==0
}
func probe(i int)time.Duration{
 u,_:=url.Parse("http://"+addr(i))
 tr:=&http.Transport{Proxy:http.ProxyURL(u),TLSClientConfig:&tls.Config{RootCAs:roots,MinVersion:tls.VersionTLS12},ResponseHeaderTimeout:15*time.Second,DisableKeepAlives:true}
 defer tr.CloseIdleConnections()
 c:=http.Client{Timeout:26*time.Second,Transport:tr,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 body:=fmt.Sprintf(`{"context":{"client":{"clientName":"WEB_REMIX","clientVersion":"1.%s.01.00","hl":"ru","gl":"US"},"user":{}},"query":"ambient"}`,time.Now().UTC().Format("20060102"))
 req,_:=http.NewRequest("POST","https://music.youtube.com/youtubei/v1/search?alt=json",bytes.NewBufferString(body))
 req.Header.Set("Content-Type","application/json")
 req.Header.Set("Origin","https://music.youtube.com")
 req.Header.Set("User-Agent","Mozilla/5.0")
 start:=time.Now()
 resp,err:=c.Do(req)
 if err!=nil{
  reason:="connection"
  if e,ok:=err.(net.Error);ok && e.Timeout(){reason="timeout"}
  if bytes.Contains([]byte(err.Error()),[]byte("x509")){reason="TLS certificate"}
  log.Printf("#%d FAIL %s",i+1,reason);return 0
 }
 defer resp.Body.Close()
 if resp.StatusCode!=200 || !valid(resp.Body){log.Printf("#%d FAIL HTTP %d or incomplete JSON",i+1,resp.StatusCode);return 0}
 elapsed:=time.Since(start)
 log.Printf("#%d OK %.2fs",i+1,elapsed.Seconds())
 return elapsed
}
type sample struct{i int; d time.Duration}
func choose(old int,rows []sample)int{
 best:=old
 var low,prev time.Duration
 for _,s:=range rows{
  if s.d<=0{continue}
  if s.i==old{prev=s.d}
  if low==0||s.d<low{best=s.i;low=s.d}
 }
 if prev>0 && low*100>=prev*80{return old}
 return best
}
func scan(){
 old:=int(current.Load())
 log.Printf("scan start selected=#%d",old+1)
 rows:=[]sample{}
 seen:=map[int]bool{}
 for _,i:=range []int{old,0,3,1,2,4,5}{
  if seen[i]{continue};seen[i]=true
  d:=probe(i)
  if d>0 {rows=append(rows,sample{i,d})}
 }
 sort.Slice(rows,func(i,j int)bool{return rows[i].d<rows[j].d})
 // Recheck the top two and incumbent; use the slower measurement.
 confirmed:=[]sample{}
 for j,s:=range rows{
  if j>=2 && s.i!=old && len(confirmed)>0{continue}
  d:=probe(s.i)
  if d==0{continue}
  if d>s.d{s.d=d}
  confirmed=append(confirmed,s)
 }
 next:=choose(old,confirmed)
 current.Store(int32(next))
 log.Printf("scan done confirmed=%d selected=#%d",len(confirmed),next+1)
}
func monitor(){
 select{case <-time.After(75*time.Second):case <-wake:}
 scan()
 for {
  select{case <-time.After(2*time.Hour):case <-wake:}
  scan()
 }
}
// Pass through the local HTTP proxy protocol unchanged; never decrypt client traffic.
func relay(c net.Conn,i int){
 defer c.Close()
 up,e:=net.DialTimeout("tcp",addr(i),4*time.Second)
 if e!=nil{return}
 defer up.Close()
 done:=make(chan struct{},2)
 cp:=func(dst,src net.Conn){
  io.Copy(dst,src)
  if tcp,ok:=dst.(*net.TCPConn);ok{tcp.CloseWrite()}
  done<-struct{}{}
 }
 go cp(up,c);go cp(c,up)
 <-done
 select{case <-done:case <-time.After(15*time.Second):}
}
func main(){
 check:=flag.Bool("check",false,"check binary only")
 flag.Parse()
 if *check {fmt.Println("mini2-route15");return}
 roots,_=x509.SystemCertPool()
 if roots==nil{roots=x509.NewCertPool()}
 for _,p:=range []string{"/system/vendor/quasar/certs/ca-certificates.crt","/system/vendor/quasar/ca-certificates.crt"}{
  if b,e:=os.ReadFile(p);e==nil{roots.AppendCertsFromPEM(b)}
 }
 l,e:=net.Listen("tcp","127.0.0.1:28410");if e!=nil{log.Fatal(e)}
 signal.Notify(wake,syscall.SIGUSR1)
 log.Print("ready selected=#1")
 go monitor()
 slots:=make(chan struct{},48)
 for{
  c,e:=l.Accept();if e!=nil{log.Fatal(e)}
  select{case slots<-struct{}{}:
    go func(c net.Conn,i int){defer func(){<-slots}();relay(c,i)}(c,int(current.Load()))
   default:c.Close()}
 }
}
