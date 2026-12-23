package voice

import (
 "bytes"
 "context"
 "encoding/json"
 "io"
 "log"
 "net"
 "path/filepath"
 "strings"
 "testing"
 "time"
)
func TestMusicRecognize(t *testing.T){
 var buf bytes.Buffer
 report:=log.New(&buf,"",0)
 r:=newMusicRecognition(true)
 r.diagnostic=true
 if r.observe(exampleMessage("assistant","finished_successfully","Включи музыку"),report){t.Fatal("assistant")}
 if r.observe(exampleMessage("user","in_progress","Дальше"),report){t.Fatal("partial")}
 if !r.observe(exampleMessage("user","finished_successfully","Дальше"),report){t.Fatal("final user")}
 if r.result().Action!="next"{t.Fatal(r.result())}
 if r.observe(exampleMessage("user","finished_successfully","Дальше"),report){t.Fatal("duplicate")}
 if strings.Contains(buf.String(),"Дальше")||strings.Contains(buf.String(),"example-sensitive-id"){t.Fatal("private log")}
 r=newMusicRecognition(true)
 if r.observe(exampleMessage("user","finished_successfully","Привет"),nil){t.Fatal("normal chat")}
 if r.observe([]byte(`{"type":"conversation.item.input_audio_transcription.completed","item_id":"different","transcript":"Дальше"}`),nil){t.Fatal("ambiguous late turn")}
}
func TestMusicIPC(t *testing.T){
 path:=filepath.Join(t.TempDir(),"control.sock")
 l,e:=net.Listen("unix",path)
 if e!=nil{t.Fatal(e)}
 defer l.Close()
 req:=make(chan musicIntent,1)
 go func(){
  c,e:=l.Accept();if e!=nil{return};defer c.Close()
  var m musicIntent
  if json.NewDecoder(c).Decode(&m)!=nil{return}
  req<-m
  io.WriteString(c,`{"state":{"status":"buffering","index":0,"queue":[{"id":"test","title":"Test"}],"logged_in":true},"auth":{"sensitive":"ignored"}}`)
 }()
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
 s,e:=musicRPC(ctx,path,musicIntent{Action:"play",Query:"тест"})
 if e!=nil||s.Status!="buffering"||s.track().ID!="test"{t.Fatal(s,e)}
 if m:=<-req;m.Action!="play"||m.Query!="тест"{t.Fatal(m)}
 if _,e=musicRPC(ctx,path,musicIntent{Action:"shell",Query:"bad"});e==nil{t.Fatal("unexpected action permitted")}
}
func TestMusicSelect(t *testing.T){
 m:=musicIntent{Action:"play"}
 if a:=selectMusicAction(m,musicState{LoggedIn:true});a.Action!="recommendations"{t.Fatal(a)}
 if a:=selectMusicAction(m,musicState{});a.Query==""{t.Fatal(a)}
 if a:=selectMusicAction(m,musicState{Status:"paused",Queue:[]musicTrack{{ID:"track"}}});a.Action!="resume"{t.Fatal(a)}
}
