package voice

import (
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "log"
 "net"
 "os"
 "os/exec"
 "strings"
 "sync"
 "time"
 "unicode"
)

const musicSocket="/tmp/ytm-alice-run/control.sock"
const musicReplyLimit=4<<20
var errMusicCommand=errors.New("local music command")

type musicTrack struct {
 ID string `json:"id"`
 Title string `json:"title"`
 Artists string `json:"artists"`
}
type musicState struct {
 Status string `json:"status"`
 Index int `json:"index"`
 Queue []musicTrack `json:"queue"`
 LoggedIn bool `json:"logged_in"`
 Aliases map[string]string `json:"-"`
}
func (s musicState) track() musicTrack{
 if s.Index<0 || s.Index>=len(s.Queue){return musicTrack{}}
 return s.Queue[s.Index]
}
func (s musicState) context() bool{
 return (s.Status=="playing"||s.Status=="buffering"||s.Status=="paused") && s.track().ID!=""
}
func (s musicState) sameTrack(t musicState)bool{
 return s.Index==t.Index && s.track().ID!=""&&s.track().ID==t.track().ID
}

func musicRPC(ctx context.Context,socket string,m musicIntent)(musicState,error){
 var empty musicState
 switch m.Action{
 case "status","play","pause","resume","stop","next","previous","recommendations","shuffle-on","shuffle-off","like","repeat-on","repeat-off","config-get":
 default:return empty,errors.New("unsupported local music action")
 }
 if len(m.Query)>1200{return empty,errors.New("music search too long")}
 conn,err:=(&net.Dialer{Timeout:1200*time.Millisecond}).DialContext(ctx,"unix",socket)
 if err!=nil{return empty,errors.New("local music service unavailable")}
 defer conn.Close()
 // Status and playback controls use short deadlines; the service's own play
 // request budget is 45 seconds. Never pass the command to a shell.
 deadline:=time.Now().Add(48*time.Second)
 if m.Action=="status"||m.Action=="pause"||m.Action=="stop"||m.Action=="config-get" {deadline=time.Now().Add(1800*time.Millisecond)}
 if d,ok:=ctx.Deadline();ok&&d.Before(deadline){deadline=d}
 if err=conn.SetDeadline(deadline);err!=nil{return empty,errors.New("music IPC deadline failed")}
 stop:=context.AfterFunc(ctx,func(){_ = conn.Close()})
 defer stop()
 request:=struct{Action string `json:"action"`;Query string `json:"query,omitempty"`}{m.Action,m.Query}
 if json.NewEncoder(conn).Encode(request)!=nil{return empty,errors.New("music request failed")}
 var out struct{State *musicState `json:"state"`;Error string `json:"error"`;Settings *struct{Aliases map[string]string `json:"voice_commands"`} `json:"settings"`}
 if json.NewDecoder(io.LimitReader(conn,musicReplyLimit)).Decode(&out)!=nil{return empty,errors.New("music response failed")}
 if m.Action=="config-get" && out.Error=="" && out.Settings!=nil && len(out.Settings.Aliases)<=40{return musicState{Aliases:out.Settings.Aliases},nil}
 if out.Error!="" || out.State==nil{return empty,errors.New("music service rejected command")}
 return *out.State,nil
}

type musicWake struct{
 initial musicState
 aliases map[string]string
 paused bool
 command *musicIntent
}

func beginMusic(ctx context.Context,report *log.Logger)*musicWake{
 w:=&musicWake{}
 // No service installed is fine; regular Voice must continue unchanged.
 if st,e:=os.Lstat(musicSocket);e!=nil||st.Mode()&os.ModeSocket==0{return w}
 s,e:=musicRPC(ctx,musicSocket,musicIntent{Action:"status"})
 if e!=nil{return w}
 w.initial=s
 if (s.Status=="playing"||s.Status=="buffering") && s.track().ID!=""{
  p,e:=musicRPC(ctx,musicSocket,musicIntent{Action:"pause"})
  if e==nil && p.Status=="paused" && s.sameTrack(p){
   w.paused=true
   report.Print("Music paused for Voice.")
  }
 }
 if cfg,e:=musicRPC(ctx,musicSocket,musicIntent{Action:"config-get"});e==nil{w.aliases=cfg.Aliases}
 return w
}

// Recognition is owned by a single voice call. No account data, no transcript
// storage. Only one accepted command may leave the call.
type musicRecognition struct{
 mu sync.Mutex
 first bool
 prior bool
 aliases map[string]string
 diagnostic bool
 delta musicDelta
 pending *musicIntent
 seen map[string]bool
 shapes map[string]bool
}
func newMusicRecognition(prior bool)*musicRecognition{
 return &musicRecognition{first:true,prior:prior,diagnostic:musicDiagnostics(),seen:map[string]bool{},shapes:map[string]bool{}}
}
func (r *musicRecognition) observe(data []byte,report *log.Logger) bool{
 w:=decodeMusicWire(data)
 if w.Kind==""{return false}
 r.mu.Lock()
 defer r.mu.Unlock()
 if r.diagnostic && len(r.shapes)<40 {
  shape:=musicWireShape(w)
  if !r.shapes[shape]{
   r.shapes[shape]=true
   if report!=nil{report.Print("Music wire: ",shape)}
  }
 }
 if r.pending!=nil{return false}
 id,text,ok:=r.delta.observe(w)
 if !ok||r.seen[id]||len(r.seen)>=128{return false}
 r.seen[id]=true
 inContext:=r.prior&&r.first
 r.first=false
 intent,match:=matchMusicAlias(text,r.aliases)
 if !match{intent,match=matchMusicIntent(text,inContext)}
 if report!=nil{
  if match{report.Print("Music user final: matched action=",intent.Action)}else if r.diagnostic{report.Print("Music user final: no match")}
 }
 if !match{return false}
 r.pending=&intent
 return true
}
func (r *musicRecognition) result()*musicIntent{
 r.mu.Lock()
 defer r.mu.Unlock()
 return r.pending
}
func musicDiagnostics()bool{
 st,e:=os.Lstat("/data/yandex-station-chatgpt-voice/music-wire")
 return e==nil && st.Mode().IsRegular()
}

func safeSpeech(s string) string{
 s=strings.Map(func(r rune)rune{if unicode.IsControl(r){return ' '};return r},s)
 a:=[]rune(strings.TrimSpace(s))
 if len(a)>180{a=a[:180]}
 return string(a)
}
func musicSpeak(ctx context.Context,text string,report *log.Logger){
 if ctx.Err()!=nil{return}
 child,cancel:=context.WithTimeout(ctx,10*time.Second)
 defer cancel()
 cmd:=exec.CommandContext(child,"/data/yam/bin/ytm-alice","say",safeSpeech(text))
 cmd.Stdout=io.Discard;cmd.Stderr=io.Discard
 if cmd.Run()!=nil && ctx.Err()==nil{report.Print("Music spoken feedback unavailable.")}
}
func restoreMusic(ctx context.Context,w *musicWake,report *log.Logger){
 if !w.paused || ctx.Err()!=nil{return}
 s,e:=musicRPC(ctx,musicSocket,musicIntent{Action:"status"})
 if e!=nil || s.Status!="paused" || !w.initial.sameTrack(s){return}
 if _,e=musicRPC(ctx,musicSocket,musicIntent{Action:"resume"});e==nil{report.Print("Music resumed after Voice.")}
}
func selectMusicAction(m musicIntent,s musicState)musicIntent{
 if m.Action!="play"||m.Query!=""{return m}
 if s.track().ID!=""&&(s.Status=="paused"||s.Status=="stopped"||s.Status=="playing"){return musicIntent{Action:"resume"}}
 if s.LoggedIn{return musicIntent{Action:"recommendations"}}
 return musicIntent{Action:"play",Query:"популярная музыка"}
}
func finishMusic(ctx context.Context,w *musicWake,report *log.Logger){
 if w==nil||ctx.Err()!=nil{return}
 if w.command==nil{restoreMusic(ctx,w,report);return}
 m:=*w.command
 s,e:=musicRPC(ctx,musicSocket,musicIntent{Action:"status"})
 if e!=nil{report.Print("Music command failed: service unavailable");return}
 if m.Action=="status"{
  t:=s.track()
  if t.ID==""||s.Status=="stopped" {
   musicSpeak(ctx,"Сейчас музыка не играет.",report)
  }else{
   musicSpeak(ctx,fmt.Sprintf("Сейчас в плеере: %s, %s.",t.Artists,t.Title),report)
  }
  restoreMusic(ctx,w,report)
  return
 }
 if m.Action=="pause" && s.Status=="paused"{
  report.Print("Music command accepted: pause")
  return
 }
 if m.Query=="мои лайки"&&!s.LoggedIn{
  report.Print("Music command failed: YouTube Music sign-in required")
  musicSpeak(ctx,"Чтобы включить избранное, подключи аккаунт YouTube Music в настройках.",report)
  restoreMusic(ctx,w,report)
  return
 }
 if m.Action=="like"{
  if !s.LoggedIn||!w.initial.context()||!w.initial.sameTrack(s){
   report.Print("Music like rejected: no stable active track or account")
   restoreMusic(ctx,w,report)
   return
  }
  m.Query=w.initial.track().ID
 }
 m=selectMusicAction(m,s)
 if _,e=musicRPC(ctx,musicSocket,m);e!=nil{
  report.Print("Music command failed: ",m.Action)
  musicSpeak(ctx,"Не удалось выполнить музыкальную команду.",report)
  if m.Action!="stop"&&m.Action!="pause"{restoreMusic(ctx,w,report)}
 }else{
  report.Print("Music command accepted: ",m.Action)
  if m.Action=="shuffle-on"||m.Action=="shuffle-off"||m.Action=="like"||m.Action=="repeat-on"||m.Action=="repeat-off"{restoreMusic(ctx,w,report)}
 }
}
