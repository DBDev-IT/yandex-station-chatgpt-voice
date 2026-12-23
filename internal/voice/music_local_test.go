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

// Reproduce the observed p/o/v sequence: user snapshot, batch patch,
// compressed continuation and final status, not a finished snapshot.
func TestMusic18CompactDelta(t *testing.T){
 r:=newMusicRecognition(false)
 var logbuf bytes.Buffer
 report:=log.New(&logbuf,"",0)
 r.diagnostic=true
 events:=[]string{
  `{"type":"chat_message_delta","delta":{"p":"","o":"add","v":{"message":{"id":"fixture-private","author":{"role":"user"},"status":"in_progress","content":{"parts":[""]}}}}}`,
  `{"type":"chat_message_delta","delta":{"o":"patch","v":[{"p":"/message/content/parts/0","o":"replace","v":"Включи песню "},{"p":"/message/metadata/secret","o":"add","v":"private-test"}]}}`,
  `{"type":"chat_message_delta","delta":{"p":"/message/content/parts/0","o":"append","v":"Imagine "}}`,
  `{"type":"chat_message_delta","delta":{"v":"Dragons Believer"}}`,
  `{"type":"chat_message_delta","delta":{"p":"","o":"patch","v":[{"p":"/message/status","o":"replace","v":"finished_successfully"},{"p":"/message/end_turn","o":"replace","v":false}]}}`,
 }
 for i,e:=range events{
  if r.observe([]byte(e),report)!=(i==len(events)-1){t.Fatalf("unexpected match on event %d",i)}
 }
 if m:=r.result();m==nil||m.Action!="play"||m.Query!="imagine dragons believer"{t.Fatal("command mismatch")}
 for _,secret:=range []string{"fixture-private","private-test","Imagine","Включи"}{
  if strings.Contains(logbuf.String(),secret){t.Fatal("private string leaked")}
 }
}

func TestMusic18AudioAndRoleBoundary(t *testing.T){
 newUser:=`{"type":"chat_message_delta","delta":{"p":"","o":"add","v":{"message":{"id":"u","author":{"role":"user"},"status":"in_progress","content":{"parts":[{"content_type":"audio_transcription","text":""}]}}}}}`
 appendText:=`{"type":"chat_message_delta","delta":{"p":"/message/content/parts/0/text","o":"append","v":"Включи музыку"}}`
 final:=`{"type":"chat_message_delta","delta":{"p":"/message/status","o":"replace","v":"finished_successfully"}}`
 for _,interrupt:=range []string{"",string(exampleMessage("assistant","in_progress","Включи музыку")),
  `{"type":"chat_message_delta","delta":{"p":"/message/author/role","o":"replace","v":"assistant"}}`,
  `{"type":"chat_message_delta","delta":{"p":"/message/content/parts/99/text","o":"append","v":"oops"}}`}{
  r:=newMusicRecognition(false)
  if r.observe([]byte(newUser),nil)||r.observe([]byte(appendText),nil){t.Fatal("matched partial")}
  if interrupt!=""&&r.observe([]byte(interrupt),nil){t.Fatal("matched interrupt")}
  if r.observe([]byte(final),nil)!=(interrupt==""){t.Fatal("invalid final recognition",interrupt)}
 }
 r:=newMusicRecognition(false)
 if r.observe([]byte(appendText),nil)||r.observe([]byte(final),nil){t.Fatal("applied delta without user owner")}
}

func TestMusic18BatchFinalText(t *testing.T){
 r:=newMusicRecognition(false)
 r.observe(exampleMessage("user","in_progress",""),nil)
 if !r.observe([]byte(`{"type":"chat_message_delta","delta":{"p":"","o":"patch","v":[{"p":"/message/content/parts/0/text","o":"replace","v":"Включи избранное"},{"p":"/message/status","o":"replace","v":"finished_successfully"}]}}`),nil){
  t.Fatal("batched final transcript not recognized")
 }
 if r.result().Query!="мои лайки"{t.Fatal("wrong query")}
}

func TestMusic19ActionsAndAliases(t *testing.T){
 for phrase, want:= range map[string]string{
  "поставь лайк":"like","добавь в мои лайки":"like","поставь на повтор":"repeat-on","выключи повтор":"repeat-off",
 }{
  got,ok:=matchMusicIntent(phrase,false)
  if !ok||got.Action!=want{t.Fatal(phrase,got)}
 }
 for phrase, want:=range map[string]string{"плюсик":"like","зацикли":"repeat-on","обычный режим":"repeat-off","покажи трек":"status"}{
  a:=want;if a=="status"{a="what"}
  got,ok:=matchMusicAlias("Алиса, "+phrase+"!",map[string]string{phrase:a})
  if !ok||got.Action!=want{t.Fatal(phrase,got)}
 }
 m,ok:=matchMusicAlias("сыграй песню Adele",map[string]string{"сыграй {query}":"play","сыграй песню {query}":"play"})
 if !ok||m.Query!="adele"{t.Fatal(m)}
 if _,ok=matchMusicAlias("опасная команда",map[string]string{"опасная команда":"shell"});ok{t.Fatal("unexpected action permitted")}
}
