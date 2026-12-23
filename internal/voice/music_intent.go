package voice

import (
 "encoding/json"
 "strings"
 "unicode"
 "unicode/utf8"
)

type musicIntent struct {
 Action string
 Query string
}

// Match complete user utterances only. Bare "дальше" or "продолжи" have
// meaning only on the first turn when a music session already exists.
func matchMusicIntent(text string, musicContext bool) (musicIntent,bool) {
 if len(text)>1200 || !utf8.ValidString(text) || strings.ContainsAny(text,"\r\n\x00") {return musicIntent{},false}
 q:=strings.ToLower(strings.TrimSpace(text))
 q=strings.ReplaceAll(q,"ё","е")
 q=strings.Trim(q," \t.,!?…;:«»\"")
 if strings.HasPrefix(q,"алиса,") {q=strings.TrimSpace(strings.TrimPrefix(q,"алиса,"))}
 if strings.HasPrefix(q,"алиса ") {q=strings.TrimSpace(strings.TrimPrefix(q,"алиса "))}
 q=strings.Join(strings.Fields(q)," ")
 q=strings.TrimSpace(strings.TrimPrefix(q,"пожалуйста "))
 q=strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(q,", пожалуйста")," пожалуйста"))
 exact:=map[string]musicIntent{
  "включи музыку":{Action:"play"},
  "поставь музыку":{Action:"play"},
  "запусти музыку":{Action:"play"},
  "включи избранное":{Action:"play",Query:"мои лайки"},
  "включи мою музыку":{Action:"play",Query:"мои лайки"},
  "включи мои лайки":{Action:"play",Query:"мои лайки"},
  "включи понравившееся":{Action:"play",Query:"мои лайки"},
  "включи любимое":{Action:"play",Query:"мои лайки"},
  "включи понравившиеся":{Action:"play",Query:"мои лайки"},
  "следующая песня":{Action:"next"},
  "следующий трек":{Action:"next"},
  "включи следующую песню":{Action:"next"},
  "включи следующий трек":{Action:"next"},
  "включи следующую":{Action:"next"},
  "предыдущая песня":{Action:"previous"},
  "предыдущий трек":{Action:"previous"},
  "включи предыдущую песню":{Action:"previous"},
  "включи предыдущий трек":{Action:"previous"},
  "включи предыдущую":{Action:"previous"},
  "пауза музыки":{Action:"pause"},
  "поставь музыку на паузу":{Action:"pause"},
  "приостанови музыку":{Action:"pause"},
  "продолжи музыку":{Action:"resume"},
  "продолжай музыку":{Action:"resume"},
  "возобнови музыку":{Action:"resume"},
  "останови музыку":{Action:"stop"},
  "выключи музыку":{Action:"stop"},
  "что сейчас играет":{Action:"status"},
  "какая песня играет":{Action:"status"},
  "что за песня":{Action:"status"},
  "перемешай музыку":{Action:"shuffle-on"},
 }
 if m,ok:=exact[q];ok{return m,true}
 if musicContext {
  short:=map[string]string{"дальше":"next","следующая":"next","следующую":"next","следующий":"next",
   "предыдущая":"previous","предыдущую":"previous","предыдущий":"previous","назад":"previous",
   "пауза":"pause","на паузу":"pause","поставь на паузу":"pause","продолжи":"resume","продолжай":"resume","стоп":"stop"}
  if a,ok:=short[q];ok{return musicIntent{Action:a},true}
 }
 // Preserve punctuation inside the search text, but require an explicit
 // music noun or YouTube marker. Ordinary smart-home verbs do not match.
 for _,p:=range []string{"включи песню ","включи трек ","включи музыку ","поставь песню ","поставь трек ",
  "включи альбом ","включи плейлист ","включи на ютубе ","включи на youtube ","включи артиста "}{
  if !strings.HasPrefix(q,p){continue}
  query:=strings.Trim(strings.TrimPrefix(q,p)," \t.,!?…;:«»\"")
  if strings.HasPrefix(p,"включи альбом "){query="альбом "+query}
  if strings.HasPrefix(p,"включи плейлист "){query="плейлист "+query}
  // Only short plain search terms; never give the player arbitrary URLs.
  if query=="" || utf8.RuneCountInString(query)>180 || strings.Contains(query,"://") ||
   strings.ContainsAny(query,"/\\{}<>") || strings.ContainsFunc(query,unicode.IsControl){return musicIntent{},false}
  return musicIntent{Action:"play",Query:query},true
 }
 return musicIntent{},false
}

// The website's control protocol is distinct from the public Realtime API.
// Accept complete, explicitly user-authored snapshots and explicit input
// transcription-completed events. Unknown/delta-only messages are diagnostic
// until their wire contract is established.
type musicWire struct {
 Kind string
 Body map[string]json.RawMessage
}

func object(raw json.RawMessage) map[string]json.RawMessage {
 var v map[string]json.RawMessage
 if len(raw)==0 || json.Unmarshal(raw,&v)!=nil {return nil}
 return v
}
func stringField(m map[string]json.RawMessage,k string) string {
 var s string
 _=json.Unmarshal(m[k],&s)
 return s
}
func decodeMusicWire(raw []byte) musicWire {
 if len(raw)>256<<10{return musicWire{}}
 m:=object(raw)
 kind:=stringField(m,"type")
 if kind=="data_message" {
  inner:=stringField(m,"data")
  if inner!="" && len(inner)<=256<<10 {m=object([]byte(inner))} else {m=object(m["data"])}
  kind=stringField(m,"type")
 }
 if p:=object(m["payload"]);p!=nil {
  if t:=stringField(p,"type");t!=""{kind=t}
  m=p
  if p2:=object(m["payload"]);p2!=nil {m=p2}
 }
 return musicWire{Kind:kind,Body:m}
}

func messageSnapshot(w musicWire) map[string]json.RawMessage {
 if m:=object(w.Body["message"]);m!=nil {return m}
 d:=object(w.Body["delta"])
 v:=object(d["v"])
 if m:=object(v["message"]);m!=nil{return m}
 if v!=nil && v["author"]!=nil{return v}
 if w.Body["author"]!=nil{return w.Body}
 return nil
}
func completeUserText(w musicWire) (id,text string, ok bool) {
 switch w.Kind {
 case "conversation.item.input_audio_transcription.completed","input_audio_transcription.completed":
  id=stringField(w.Body,"item_id")
  if id==""{id=stringField(w.Body,"event_id")}
  text=stringField(w.Body,"transcript")
  return id,text,id!="" && len(id)<=128 && text!="" && len(text)<=1200
 case "chat_message_delta","chat_message","chat_message_completed":
  m:=messageSnapshot(w)
  if stringField(object(m["author"]),"role")!="user" || stringField(m,"status")!="finished_successfully"{return "","",false}
  id=stringField(m,"id")
  if id==""||len(id)>128{return "","",false}
  c:=object(m["content"])
  var parts []json.RawMessage
  if json.Unmarshal(c["parts"],&parts)!=nil || len(parts)!=1{return "","",false}
  if json.Unmarshal(parts[0],&text)!=nil {
   text=stringField(object(parts[0]),"text")
  }
  return id,text,text!=""&&len(text)<=1200
 }
 return "","",false
}

func safeEventWord(s string) string {
 switch s {
 case "chat_message_delta","chat_message","chat_message_completed","conversation.item.input_audio_transcription.completed",
  "input_audio_transcription.completed","state_update","usage_update","goodbye","tool_update","error","session.error",
  "response.audio_transcript.done","response.audio_transcript.delta","response.done","conversation.item.created",
  "conversation.item.input_audio_transcription.delta","input_audio_buffer.speech_started","input_audio_buffer.speech_stopped",
  "audio_transcription","transcription","transcription_update","message","message_update","transcript","transcript_update",
  "response","conversation_update","voice_state_update","session.update","data_message":
  return s
 default:
  return "other"
 }
}

// Only field names from this fixed set may appear in diagnostics. No text,
// IDs, URLs, credentials, or raw event values are logged.
func musicWireShape(w musicWire) string {
 keys:=[]string{"delta","message","author","content","status","transcript","item","item_id","event_id","role","text","parts","is_final","final","new_state","update_type","p","o","v","end_turn","message_id","data","metadata","path","op","value"}
 list:=func(m map[string]json.RawMessage) string {
  var found []string
  for _,k:=range keys{if _,ok:=m[k];ok{found=append(found,k)}}
  if len(found)==0{return "-"}
  return strings.Join(found,",")
 }
 out:="type="+safeEventWord(w.Kind)+" fields="+list(w.Body)
 if d:=object(w.Body["delta"]);d!=nil{
  out+=" delta="+list(d)
  if v:=object(d["v"]);v!=nil{out+=" value="+list(v)}
  p:=stringField(d,"p")
  switch p{
  case "/message/status","/message/content/parts/0","/message/content/parts","/message/author/role","/message/end_turn","/message","/message/content","/message/metadata":out+=" path="+p
  }
  switch op:=stringField(d,"o");op{case "add","replace","append","patch","remove":out+=" op="+op}
 }
 var patches []json.RawMessage
 if json.Unmarshal(w.Body["delta"], &patches)==nil && len(patches)>0 {
  out+=" delta_array"
  if d:=object(patches[0]);d!=nil {out+=" delta_item="+list(d)}
 }
 if m:=messageSnapshot(w);m!=nil{
  role:=stringField(object(m["author"]),"role")
  switch role{case "user","assistant","system","tool":default:role="unknown"}
  status:=stringField(m,"status")
  switch status{case "finished_successfully","in_progress","finished","failed","complete":default:status="unknown"}
  out+=" role="+role+" status="+status+" message="+list(m)+" content="+list(object(m["content"]))
 }
 if w.Kind=="state_update" {
  switch s:=stringField(w.Body,"new_state");s{case "listening","speaking","thinking","idle":out+=" state="+s}
 }
 return out
}
