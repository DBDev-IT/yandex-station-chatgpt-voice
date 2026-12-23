package voice

import (
 "encoding/json"
 "strconv"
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
  "поставь лайк":{Action:"like"},
  "поставь лайк песне":{Action:"like"},
  "добавь в мои лайки":{Action:"like"},
  "добавь в лайки":{Action:"like"},
  "добавь в избранное":{Action:"like"},
  "добавь эту песню в избранное":{Action:"like"},
  "поставь на повтор":{Action:"repeat-on"},
  "поставь песню на повтор":{Action:"repeat-on"},
  "включи повтор":{Action:"repeat-on"},
  "повторяй эту песню":{Action:"repeat-on"},
  "выключи повтор":{Action:"repeat-off"},
  "отключи повтор":{Action:"repeat-off"},
  "убери повтор":{Action:"repeat-off"},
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
  text=musicText(m["content"])
  return id,text,text!=""&&len(text)<=1200
 }
 return "","",false
}

// A user message may be plain text or an audio transcription object. Do
// not concatenate unrelated content parts or extract strings from metadata.
func musicText(raw json.RawMessage) string {
 c:=object(raw)
 var parts []json.RawMessage
 if json.Unmarshal(c["parts"],&parts)!=nil || len(parts)<1 || len(parts)>4{return ""}
 result:=""
 for _,part:=range parts{
  var text string
  if json.Unmarshal(part,&text)!=nil{
   m:=object(part)
   if m==nil{return ""}
   kind:=stringField(m,"content_type")
   switch kind{
   case "", "text","audio_transcription","transcription","audio_asset_pointer","audio","input_audio":
   default:return ""
   }
   for _,k:=range []string{"text","transcript","transcription"}{
    v:=stringField(m,k)
    if v!=""{
     if text!="" && text!=v{return ""}
     text=v
    }
   }
   if text=="" && kind!="audio_asset_pointer" && kind!="audio" && kind!="input_audio"{continue}
  }
  if strings.TrimSpace(text)==""{continue}
  if result!=""&&result!=text{return ""}
  result=text
 }
 if len(result)>1200{return ""}
 return result
}

// musicDelta assembles exactly one explicitly user-authored message in RAM.
// The compact p/o/v wire format can omit p and o on subsequent operations.
// A new message snapshot (including an assistant or tool) switches the
// active target. Never run a command on partial text or on an unknown target.
type musicDelta struct {
 message map[string]any
 path, op string
 havePath, haveOp bool
}
func (d *musicDelta) clear(){
 d.message=nil
 d.path,d.op="",""
 d.havePath,d.haveOp=false,false
}
func (d *musicDelta) snapshot(m map[string]json.RawMessage){
 d.clear()
 if stringField(object(m["author"]),"role")!="user"{return}
 id:=stringField(m,"id")
 if id==""||len(id)>128{return}
 // Keep only the fields needed for role, finality and transcription.
 var content any
 if len(m["content"])>32768 || json.Unmarshal(m["content"],&content)!=nil{return}
 d.message=map[string]any{
  "id":id,"author":map[string]any{"role":"user"},
  "status":stringField(m,"status"),"content":content,
 }
}
func (d *musicDelta) final()(string,string,bool){
 if d.message==nil || d.message["status"]!="finished_successfully"{return "","",false}
 id,ok:=d.message["id"].(string)
 raw,e:=json.Marshal(d.message["content"])
 if !ok||e!=nil||len(raw)>32768{return "","",false}
 text:=musicText(raw)
 if text==""{return "","",false}
 d.clear()
 return id,text,true
}

// Apply a bounded JSON-pointer operation. Map and array mutations are
// limited to the small user content subtree, not arbitrary event fields.
func musicPatchValue(node any, path []string, op string, value any)(any,bool){
 if len(path)==0{
  switch op{
  case "add","replace":return value,true
  case "append":
   a,ok:=node.(string); b,bok:=value.(string)
   if !ok||!bok||len(a)+len(b)>32768{return nil,false}
   return a+b,true
  }
  return nil,false
 }
 switch obj:=node.(type){
 case map[string]any:
  if len(path)==1&&op=="remove"{if _,ok:=obj[path[0]];!ok{return nil,false};delete(obj,path[0]);return obj,true}
  old,exists:=obj[path[0]]
  if !exists && !(len(path)==1 && op=="add"){return nil,false}
  next,ok:=musicPatchValue(old,path[1:],op,value)
  if !ok{return nil,false}
  obj[path[0]]=next
  return obj,true
 case []any:
  i,e:=strconv.Atoi(path[0])
  if len(path)==1&&op=="add"&&path[0]=="-"{i=len(obj);e=nil}
  if e!=nil||i<0||i>len(obj){return nil,false}
  if len(path)==1&&op=="add"{
   if len(obj)>=32{return nil,false}
   obj=append(obj,nil);copy(obj[i+1:],obj[i:]);obj[i]=value
   return obj,true
  }
  if i>=len(obj){return nil,false}
  if len(path)==1&&op=="remove"{return append(obj[:i],obj[i+1:]...),true}
  next,ok:=musicPatchValue(obj[i],path[1:],op,value)
  if !ok{return nil,false}
  obj[i]=next
  return obj,true
 }
 return nil,false
}

func (d *musicDelta) apply(path,op string,raw json.RawMessage,depth int)bool{
 if depth>4||len(path)>256||len(raw)>65536{return false}
 if op=="patch" {
  var batch []json.RawMessage
  if json.Unmarshal(raw,&batch)!=nil||len(batch)>64{return false}
  var lp,lo string
  hp,ho:=false,false
  for _,entry:=range batch{
   item:=object(entry)
   if item==nil{return false}
   if _,ok:=item["p"];ok{lp=stringField(item,"p");hp=true}
   if _,ok:=item["o"];ok{lo=stringField(item,"o");ho=true}
   if !hp||!ho{return false}
   target:=lp
   if path!="" && !strings.HasPrefix(lp,"/message") {target=strings.TrimSuffix(path,"/")+lp}
   if !d.apply(target,lo,item["v"],depth+1){return false}
  }
  return true
 }
 if d.message==nil{return false}
 if path=="/message/status" && (op=="replace"||op=="add"){
  var status string
  if json.Unmarshal(raw,&status)!=nil||len(status)>64{return false}
  d.message["status"]=status
  return true
 }
 // User provenance and message identity must not change in a patch.
 if path=="/message/id"||path=="/message/author"||strings.HasPrefix(path,"/message/author/"){return false}
 if path=="/message/content" || strings.HasPrefix(path,"/message/content/"){
  var v any
  if op!="remove" && json.Unmarshal(raw,&v)!=nil{return false}
  tail:=strings.TrimPrefix(path,"/message/content")
  var keys []string
  if tail!=""{
   keys=strings.Split(strings.TrimPrefix(tail,"/"),"/")
   if len(keys)>10{return false}
   for i,k:= range keys{keys[i]=strings.ReplaceAll(strings.ReplaceAll(k,"~1","/"),"~0","~")}
  }
  next,ok:=musicPatchValue(d.message["content"],keys,op,v)
  if !ok{return false}
  b,e:=json.Marshal(next)
  if e!=nil||len(b)>32768{return false}
  d.message["content"]=next
  return true
 }
 // Non-content message fields cannot affect the command.
 if strings.HasPrefix(path,"/message/metadata/")||path=="/message/metadata"||path=="/message/end_turn"||
    path=="/message/recipient"||path=="/message/channel"||path=="/message/create_time"||
    path=="/message/update_time"||path=="/message/weight"||path=="/message/parent_id"||
    path=="/message/children"||path=="/message/conversation_id"{return true}
 return false
}
func (d *musicDelta) observe(w musicWire)(string,string,bool){
 if w.Kind!="chat_message_delta"&&w.Kind!="chat_message"&&w.Kind!="chat_message_completed"{
  return completeUserText(w)
 }
 if m:=messageSnapshot(w);m!=nil{
  d.snapshot(m)
  item:=object(w.Body["delta"])
  // Snapshots define a fresh target. Explicit p/o may be inherited later.
  if _,ok:=item["p"];ok{d.path=stringField(item,"p");d.havePath=true}
  if _,ok:=item["o"];ok{d.op=stringField(item,"o");d.haveOp=true}
  if d.message!=nil&&!d.havePath{d.path="";d.havePath=true}
  return d.final()
 }
 if d.message==nil{return "","",false}
 item:=object(w.Body["delta"])
 if item==nil{d.clear();return "","",false}
 if _,ok:=item["p"];ok{d.path=stringField(item,"p");d.havePath=true}
 if _,ok:=item["o"];ok{d.op=stringField(item,"o");d.haveOp=true}
 if !d.havePath||!d.haveOp||!d.apply(d.path,d.op,item["v"],0){
  d.clear()
  return "","",false
 }
 return d.final()
}

func safeEventWord(s string) string {
 switch s {
 case "chat_message_delta","chat_message","chat_message_completed","conversation.item.input_audio_transcription.completed",
  "input_audio_transcription.completed","state_update","usage_update","goodbye","tool_update","error","session.error",
  "response.audio_transcript.done","response.audio_transcript.delta","response.done","conversation.item.created",
  "conversation.item.input_audio_transcription.delta","input_audio_buffer.speech_started","input_audio_buffer.speech_stopped",
  "audio_transcription","transcription","transcription_update","message","message_update","transcript","transcript_update",
  "user_transcription","user_transcript","audio_transcript","input_transcription","transcription_complete",
  "transcript_complete","user_message","user_message_transcription","speech_transcription","final_transcript",
  "response","conversation_update","voice_state_update","session.update","data_message":
  return s
 default:
  return "other"
 }
}

// Only field names from this fixed set may appear in diagnostics. No text,
// IDs, URLs, credentials, or raw event values are logged.
func musicWireShape(w musicWire) string {
 keys:=[]string{"id","delta","message","author","content","status","transcript","item","item_id","event_id","role","text","parts","is_final","final","new_state","update_type","p","o","v","end_turn","message_id","data","metadata","path","op","value","content_type","transcription"}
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
  out+=" path="+musicSafePath(stringField(d,"p"))
  var batch []json.RawMessage
  if json.Unmarshal(d["v"],&batch)==nil && len(batch)>0 {
   var shapes []string
   for _,part:=range batch{
    if len(shapes)>=16{break}
    patch:=object(part)
    if patch!=nil{shapes=append(shapes,musicSafePath(stringField(patch,"p"))+":"+musicSafeOp(stringField(patch,"o")))}
   }
   out+=" batch="+strings.Join(shapes,",")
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
  var parts []json.RawMessage
  if json.Unmarshal(object(m["content"])["parts"],&parts)==nil && len(parts)>0{
   var kinds []string
   for _,part:=range parts{
    if len(kinds)>=4{break}
    if obj:=object(part);obj!=nil{kinds=append(kinds,"object("+list(obj)+")")}else{
     var s string
     if json.Unmarshal(part,&s)==nil{kinds=append(kinds,"string")}else{kinds=append(kinds,"other")}
    }
   }
   out+=" parts="+strings.Join(kinds,",")
  }
 }
 if w.Kind=="state_update" {
  switch s:=stringField(w.Body,"new_state");s{case "listening","speaking","thinking","idle":out+=" state="+s}
 }
 return out
}

func musicSafePath(p string)string{
 switch p {
 case "":return "root-or-omitted"
 case "/message","/message/status","/message/id","/message/author","/message/author/role","/message/end_turn","/message/content","/message/content/parts","/message/content/parts/0","/message/content/parts/1","/message/content/parts/-","/message/content/parts/0/text","/message/content/parts/1/text","/message/content/parts/0/transcript","/message/content/parts/0/transcription","/message/content/parts/1/transcription","/message/metadata","/message/recipient","/message/channel","/message/update_time","/status","/content","/content/parts/0","/content/parts/0/text","/content/parts/0/transcription","/end_turn":return p
 default:
  if strings.HasPrefix(p,"/message/metadata/"){return "metadata-child"}
  if strings.HasPrefix(p,"/message/content/"){return "content-child"}
  return "other-path"
 }
}
func musicSafeOp(op string)string{
 switch op{case "add","replace","append","patch","remove":return op}
 return "other"
}

func musicAliasNormalize(s string) string {
 s=strings.Map(func(r rune) rune {
  switch r {case ',', '.', '!', '?', '«', '»':return -1}
  return unicode.ToLower(r)
 },s)
 s=strings.Join(strings.Fields(s)," ")
 s=strings.TrimSpace(strings.TrimPrefix(s,"алиса "))
 return strings.TrimSpace(strings.TrimSuffix(s," пожалуйста"))
}
func matchMusicAlias(text string,aliases map[string]string)(musicIntent,bool){
 if len(text)>1200||strings.ContainsAny(text,"\r\n\x00")||len(aliases)>40{return musicIntent{},false}
 q:=musicAliasNormalize(text)
 if a,ok:=aliases[q];ok{
  switch a{
  case "what":return musicIntent{Action:"status"},true
  case "recommendations","pause","resume","stop","next","previous","shuffle-on","shuffle-off","like","repeat-on","repeat-off":
   return musicIntent{Action:a},true
  }
 }
 best:=""
 for phrase,a:=range aliases{
  if a!="play"||!strings.HasSuffix(phrase," {query}")||strings.Count(phrase,"{query}")!=1{continue}
  prefix:=strings.TrimSuffix(phrase,"{query}")
  if len(prefix)>len(best)&&strings.HasPrefix(q,prefix){best=prefix}
 }
 if best==""{return musicIntent{},false}
 // Reuse the same safe search policy, not arbitrary URLs or shell strings.
 return matchMusicIntent("включи песню "+strings.TrimSpace(q[len(best):]),false)
}
