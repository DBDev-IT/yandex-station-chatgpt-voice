// Route16: local, opaque HTTP proxy relay for the installed Xray inbounds.
// Health checks use public search metadata. Playback is observed only via local IPC.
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
 "path/filepath"
 "sort"
 "strconv"
 "strings"
 "sync/atomic"
 "syscall"
 "time"
)

const (
 base = 28411
 count = 6
 limit = 4 << 20
 healthInterval = 5 * time.Minute
 fullInterval = 2 * time.Hour
 stateFile = "/data/mini2-route15/selected"
 controlSocket = "/tmp/ytm-alice-run/control.sock"
)
var current atomic.Int32
var roots *x509.CertPool
var wake = make(chan os.Signal, 1)
var networkWake = make(chan struct{}, 1)

func addr(i int) string { return fmt.Sprintf("127.0.0.1:%d", base+i) }

func valid(r io.Reader) bool {
 var obj struct {
  Contents map[string]json.RawMessage `json:"contents"`
  Error json.RawMessage `json:"error"`
 }
 b, err := io.ReadAll(io.LimitReader(r, limit+1))
 if err != nil || len(b)>limit || json.Unmarshal(b,&obj)!=nil || len(obj.Contents)==0 || len(obj.Error)!=0 { return false }
 // Require search items, not merely an empty shell of a search response.
 for _, c := range obj.Contents {
  if bytes.Contains(c, []byte(`"musicResponsiveListItemRenderer"`)) && bytes.Contains(c, []byte(`"videoId"`)) { return true }
 }
 return false
}

func searchBody(now time.Time) []byte {
 return []byte(fmt.Sprintf(`{"context":{"client":{"clientName":"WEB_REMIX","clientVersion":"1.%s.01.00","gl":"US","hl":"ru"},"user":{}},"params":"EgWKAQIIAWoMEA4QChADEAQQCRAF","query":"ambient"}`,now.UTC().Format("20060102")))
}

func probe(i int) time.Duration {
 u,_ := url.Parse("http://"+addr(i))
 tr := &http.Transport{
  Proxy:http.ProxyURL(u), TLSClientConfig:&tls.Config{RootCAs:roots,MinVersion:tls.VersionTLS12},
  ResponseHeaderTimeout:15*time.Second, TLSHandshakeTimeout:15*time.Second,
  DialContext:(&net.Dialer{Timeout:10*time.Second}).DialContext, DisableKeepAlives:true,
 }
 defer tr.CloseIdleConnections()
 c:=http.Client{Timeout:30*time.Second,Transport:tr,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 req,_:=http.NewRequest("POST","https://music.youtube.com/youtubei/v1/search?alt=json",bytes.NewReader(searchBody(time.Now())))
 req.Header.Set("Content-Type","application/json")
 req.Header.Set("Origin","https://music.youtube.com")
 req.Header.Set("User-Agent","Mozilla/5.0")
 start:=time.Now()
 resp,err:=c.Do(req)
 if err!=nil {
  reason:="connection"
  if e,ok:=err.(net.Error);ok && e.Timeout(){reason="timeout"}
  if strings.Contains(err.Error(),"x509"){reason="TLS certificate"}
  log.Printf("#%d FAIL %s",i+1,reason)
  return 0
 }
 defer resp.Body.Close()
 if resp.StatusCode!=http.StatusOK {
  log.Printf("#%d FAIL HTTP %d",i+1,resp.StatusCode)
  return 0
 }
 if !valid(resp.Body) {
  log.Printf("#%d FAIL incomplete JSON or no song items",i+1)
  return 0
 }
 elapsed:=time.Since(start)
 log.Printf("#%d OK %.2fs",i+1,elapsed.Seconds())
 return elapsed
}

type sample struct{i int; d time.Duration}
func choose(old int,rows []sample) int {
 best:=old
 var low,prev time.Duration
 for _,s:=range rows {
  if s.d<=0{continue}
  if s.i==old{prev=s.d}
  if low==0||s.d<low{best=s.i;low=s.d}
 }
 if prev>0 && low*100>=prev*80{return old}
 return best
}

func loadSelection(path string) int {
 st,err:=os.Lstat(path)
 if err!=nil || !st.Mode().IsRegular() || st.Size()>16 {return 0}
 b,err:=os.ReadFile(path)
 if err!=nil{return 0}
 n,err:=strconv.Atoi(strings.TrimSpace(string(b)))
 if err!=nil||n<1||n>count{return 0}
 return n-1
}
func saveSelection(path string,i int) error {
 if i<0||i>=count{return fmt.Errorf("invalid route")}
 // Write only if changed; avoid unnecessary flash wear.
 if b,e:=os.ReadFile(path);e==nil && string(b)==fmt.Sprintf("%d\n",i+1){return nil}
 f,e:=os.CreateTemp(filepath.Dir(path),".selected-")
 if e!=nil{return e}
 defer os.Remove(f.Name())
 _,e=f.WriteString(fmt.Sprintf("%d\n",i+1))
 if e==nil{e=f.Sync()}
 ce:=f.Close()
 if e!=nil{return e}
 if ce!=nil{return ce}
 return os.Rename(f.Name(),path)
}

type playback struct {
 Status string `json:"status"`
 Position int64 `json:"position_ms"`
}
func readPlayback(path string) (playback,error) {
 var p struct{State *playback `json:"state"`}
 c,e:=net.DialTimeout("unix",path,2*time.Second)
 if e!=nil{return playback{},e}
 defer c.Close()
 c.SetDeadline(time.Now().Add(2*time.Second))
 if _,e=io.WriteString(c,"{\"action\":\"status\"}\n");e!=nil{return playback{},e}
 if e=json.NewDecoder(io.LimitReader(c,4<<20)).Decode(&p);e!=nil{return playback{},e}
 if p.State==nil{return playback{},fmt.Errorf("no state")}
 return *p.State,nil
}
func idle(p playback,e error) bool {
 return e==nil && (p.Status=="stopped" || p.Status=="error")
}
func canSwitch() bool {
 p,e:=readPlayback(controlSocket)
 if e!=nil {
  // Before the music daemon starts there are no existing audio sessions.
  if _,se:=os.Lstat(controlSocket);os.IsNotExist(se){return true}
 }
 return idle(p,e)
}

// A route is confirmed by two complete search responses. Early recovery avoids
// waiting for every slow endpoint after a failure of the current route.
func recoverScan(old int, test func(int)time.Duration) []sample {
 seen:=map[int]bool{}
 for _,i:=range []int{old,0,3,1,2,4,5}{
  if seen[i]{continue}
  seen[i]=true
  a:=test(i)
  if a==0{continue}
  b:=test(i)
  if b>0{return []sample{{i,max(a,b)}}}
 }
 return nil
}
func fullScan(old int,test func(int)time.Duration) []sample {
 rows:=[]sample{}
 seen:=map[int]bool{}
 for _,i:=range []int{old,0,3,1,2,4,5}{
  if seen[i]{continue}
  seen[i]=true
  if d:=test(i);d>0{rows=append(rows,sample{i,d})}
 }
 sort.SliceStable(rows,func(i,j int)bool{return rows[i].d<rows[j].d})
 confirmed:=[]sample{}
 for j,s:=range rows{
  if j>=2 && s.i!=old && len(confirmed)>0{continue}
  if d:=test(s.i);d>0{
   s.d=max(d,s.d)
   confirmed=append(confirmed,s)
  }
 }
 return confirmed
}
// Only the monitor changes current. Never move an already open TCP connection.
func scan(recover bool) (healthy,deferred bool) {
 old:=int(current.Load())
 log.Printf("scan start selected=#%d recovery=%t",old+1,recover)
 var rows []sample
 if recover{rows=recoverScan(old,probe)}else{rows=fullScan(old,probe)}
 if len(rows)==0{
  log.Printf("scan done confirmed=0 selected=#%d; retry in 5m",old+1)
  return false,false
 }
 next:=choose(old,rows)
 if next!=old && !canSwitch(){
  log.Printf("scan done confirmed=%d selected=#%d candidate=#%d deferred (player active or status unknown)",len(rows),old+1,next+1)
  return false,true
 }
 current.Store(int32(next))
 if err:=saveSelection(stateFile,next);err!=nil{log.Print("cannot save selected route")}
 log.Printf("scan done confirmed=%d selected=#%d",len(rows),next+1)
 return true,false
}
func notifyNetworkFailure(){
 select{case networkWake<-struct{}{}:default:}
}
func monitor(){
 // Give Xray a brief head start. SIGUSR1 still requests an immediate scan.
 select{case <-time.After(8*time.Second):case <-wake:}
 healthy,pending:=scan(true)
 nextHealth:=time.Now().Add(healthInterval)
 nextFull:=time.Now().Add(fullInterval)
 lastCheck:=time.Now()
 tick:=time.NewTicker(15*time.Second)
 defer tick.Stop()
 previous:=""
 lastPos:=int64(-1)
 progress:=false
 for {
  force:=false
  check:=false
  full:=false
  select{
  case <-wake:
   force=true
  case <-networkWake:
   check=time.Since(lastCheck)>=time.Minute
  case <-tick.C:
   p,e:=readPlayback(controlSocket)
   if e==nil{
    if p.Status=="playing" && previous=="playing" && p.Position>lastPos {
     if !progress{log.Print("player progress observed via local status")}
     progress=true
    }else if p.Status!="playing"{progress=false}
    if p.Status=="error" && previous!="error"{
     // A player error alone is not proof of a failing route.
     check=time.Since(lastCheck)>=time.Minute
    }
    previous=p.Status
    lastPos=p.Position
    if pending && idle(p,e){check=true}
   }
   if !time.Now().Before(nextHealth){check=true}
   if !time.Now().Before(nextFull){full=true}
  }
  if force || full {
   healthy,pending=scan(false)
   nextFull=time.Now().Add(fullInterval)
  }else if check {
   if pending && !canSwitch(){
    nextHealth=time.Now().Add(healthInterval)
    continue
   }
   if !healthy || pending {
    healthy,pending=scan(true)
   }else{
    i:=int(current.Load())
    // Confirm failure before changing a healthy route.
    if probe(i)==0 && probe(i)==0{
     healthy,pending=scan(true)
    }
   }
  }else{continue}
  lastCheck=time.Now()
  nextHealth=lastCheck.Add(healthInterval)
 }
}

// Pass the original HTTP proxy protocol through unchanged. No TLS interception,
// no replay of a partially sent request, and no movement of live connections.
func relay(c net.Conn,i int){
 defer c.Close()
 up,e:=net.DialTimeout("tcp",addr(i),4*time.Second)
 if e!=nil{notifyNetworkFailure();return}
 defer up.Close()
 done:=make(chan struct{},2)
 cp:=func(dst,src net.Conn, downstream bool){
  n,err:=io.Copy(dst,src)
  if downstream && (n==0 || err!=nil){notifyNetworkFailure()}
  if tcp,ok:=dst.(*net.TCPConn);ok{tcp.CloseWrite()}
  done<-struct{}{}
 }
 go cp(up,c,false);go cp(c,up,true)
 <-done
 select{case <-done:case <-time.After(15*time.Second):}
}
func main(){
 check:=flag.Bool("check",false,"check binary only")
 flag.Parse()
 if *check {fmt.Println("mini2-route16");return}
 roots,_=x509.SystemCertPool()
 if roots==nil{roots=x509.NewCertPool()}
 for _,p:=range []string{"/system/vendor/quasar/certs/ca-certificates.crt","/system/vendor/quasar/ca-certificates.crt"}{
  if b,e:=os.ReadFile(p);e==nil{roots.AppendCertsFromPEM(b)}
 }
 l,e:=net.Listen("tcp","127.0.0.1:28410");if e!=nil{log.Fatal(e)}
 current.Store(int32(loadSelection(stateFile)))
 signal.Notify(wake,syscall.SIGUSR1)
 log.Printf("Route16 ready selected=#%d",current.Load()+1)
 go monitor()
 slots:=make(chan struct{},48)
 for{
  c,e:=l.Accept();if e!=nil{log.Fatal(e)}
  select{case slots<-struct{}{}:
    go func(c net.Conn,i int){defer func(){<-slots}();relay(c,i)}(c,int(current.Load()))
   default:c.Close()}
 }
}
