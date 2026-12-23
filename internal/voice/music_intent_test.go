package voice

import (
 "encoding/json"
 "strings"
 "testing"
)
func TestMusicIntents(t *testing.T){
 for _,c:=range []struct{text string; prior bool; action, query string}{
  {"Алиса, включи музыку!",false,"play",""},
  {"Включи избранное.",false,"play","мои лайки"},
  {"Включи песню Imagine Dragons Believer",false,"play","imagine dragons believer"},
  {"Включи плейлист Джаз",false,"play","плейлист джаз"},
  {"Следующий трек",false,"next",""},
  {"Дальше.",true,"next",""},
  {"Дальше.",false,"",""},
  {"Продолжи",true,"resume",""},
  {"Пауза",false,"",""},
  {"Останови музыку",false,"stop",""},
  {"Что сейчас играет?",true,"status",""},
  {"Включи свет",false,"",""},
  {"Расскажи о музыке",false,"",""},
  {"Не включай музыку",false,"",""},
  {"Включи песню https://invalid.example",false,"",""},
  {"Включи песню a\nb",false,"",""},
 }{
  got,ok:=matchMusicIntent(c.text,c.prior)
  if ok!=(c.action!="")||got.Action!=c.action||got.Query!=c.query{t.Errorf("%q: %#v %t",c.text,got,ok)}
 }
}
func exampleMessage(role,status,text string) []byte{
 m:=map[string]any{"type":"chat_message_delta","delta":map[string]any{"v":map[string]any{"message":map[string]any{
  "id":"example-sensitive-id","author":map[string]any{"role":role},"status":status,
  "content":map[string]any{"parts":[]any{map[string]string{"text":text}}},
 }}}}
 b,_:=json.Marshal(m)
 return b
}
func TestMusicWireFinalUserOnly(t *testing.T){
 for _,c:=range []struct{role,status string;want bool}{
  {"user","finished_successfully",true},
  {"assistant","finished_successfully",false},
  {"user","in_progress",false},
  {"tool","finished_successfully",false},
  {"","finished_successfully",false},
 }{
  raw:=exampleMessage(c.role,c.status,"Включи музыку")
  b,_:=json.Marshal(map[string]string{"type":"data_message","data":string(raw)})
  w:=decodeMusicWire(b)
  _,text,ok:=completeUserText(w)
  if ok!=c.want||ok&&text!="Включи музыку"{t.Fatal(c,ok,text)}
  shape:=musicWireShape(w)
  if strings.Contains(shape,"example-sensitive-id")||strings.Contains(shape,"Включи"){t.Fatal("private fields leaked")}
 }
 w:=decodeMusicWire([]byte(`{"type":"conversation.item.input_audio_transcription.completed","item_id":"x","transcript":"Пауза"}`))
 if _,s,ok:=completeUserText(w);!ok||s!="Пауза"{t.Fatal("input transcript",s,ok)}
 w=decodeMusicWire([]byte(`{"type":"response.audio_transcript.done","item_id":"x","transcript":"Включи музыку"}`))
 if _,_,ok:=completeUserText(w);ok{t.Fatal("assistant transcript admitted")}
 w=decodeMusicWire([]byte(`{"type":"chat_message_delta","delta":{"p":"/message/content/parts/0","o":"append","v":"Включи музыку"}}`))
 if _,_,ok:=completeUserText(w);ok{t.Fatal("partial delta admitted")}
}
