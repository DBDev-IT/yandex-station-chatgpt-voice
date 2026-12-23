package main

import (
 "encoding/json"
 "io"
 "net"
 "os"
 "path/filepath"
 "reflect"
 "strings"
 "testing"
 "time"
)

func TestProbe(t *testing.T){
 good:=`{"contents":{"foo":{"musicResponsiveListItemRenderer":{"videoId":"test"}}}}`
 for s,w:=range map[string]bool{
  good:true,`{"contents":`:false,`<html>`:false,`{"error":{}}`:false,`{"contents":{"x":1}}`:false,
 }{
  if valid(strings.NewReader(s))!=w{t.Fatal(s)}
 }
 if valid(strings.NewReader(good+strings.Repeat(" ",limit))){t.Fatal("size")}
 var body map[string]any
 if err:=json.Unmarshal(searchBody(time.Date(2026,12,23,0,0,0,0,time.UTC)),&body);err!=nil{t.Fatal(err)}
 if body["params"]!="EgWKAQIIAWoMEA4QChADEAQQCRAF"{t.Fatal("filter mismatch")}
}
func TestChoice(t *testing.T){
 for _,c:=range []struct{a,b time.Duration;want int}{{12540,15630,0},{12000,10500,0},{12000,7000,3},{0,15000,3},{0,0,0}}{
  if choose(0,[]sample{{0,c.a},{3,c.b}})!=c.want{t.Fatal(c)}
 }
}
func TestRecovery(t *testing.T){
 calls:=[]int{}
 rows:=recoverScan(0,func(i int)time.Duration{
  calls=append(calls,i)
  if i==3{return time.Second}
  return 0
 })
 if !reflect.DeepEqual(calls,[]int{0,3,3})||choose(0,rows)!=3{t.Fatal(calls,rows)}
 rows=recoverScan(0,func(i int)time.Duration{return 0})
 if len(rows)!=0{t.Fatal(rows)}
}
func TestSavedSelection(t *testing.T){
 path:=filepath.Join(t.TempDir(),"selected")
 if loadSelection(path)!=0{t.Fatal("default")}
 if e:=saveSelection(path,3);e!=nil{t.Fatal(e)}
 if loadSelection(path)!=3{t.Fatal("persist")}
 if e:=os.WriteFile(path,[]byte("99\n"),0600);e!=nil{t.Fatal(e)}
 if loadSelection(path)!=0{t.Fatal("bad value")}
}
func TestPlaybackGuard(t *testing.T){
 for _,s:=range []string{"playing","buffering","paused","searching",""}{
  if idle(playback{Status:s},nil){t.Fatal(s)}
 }
 if !idle(playback{Status:"stopped"},nil)||!idle(playback{Status:"error"},nil){t.Fatal("idle")}
 path:=filepath.Join(t.TempDir(),"sock")
 l,e:=net.Listen("unix",path)
 if e!=nil{t.Fatal(e)}
 defer l.Close()
 go func(){
  c,e:=l.Accept();if e!=nil{return};defer c.Close()
  var r map[string]string
  if json.NewDecoder(c).Decode(&r)!=nil||r["action"]!="status"{return}
  io.WriteString(c,`{"state":{"status":"playing","position_ms":12000,"queue":[]}}`)
 }()
 p,e:=readPlayback(path)
 if e!=nil||p.Status!="playing"||p.Position!=12000{t.Fatal(p,e)}
}
func TestRelay(t *testing.T){
 l,err:=net.Listen("tcp",addr(0));if err!=nil{t.Fatal(err)};defer l.Close()
 go func(){c,e:=l.Accept();if e!=nil{return};defer c.Close();io.Copy(c,c)}()
 a,b:=net.Pipe();defer a.Close();go relay(b,0)
 a.SetDeadline(time.Now().Add(5*time.Second));a.Write([]byte("abcd"))
 buf:=make([]byte,4);if _,err=io.ReadFull(a,buf);err!=nil||string(buf)!="abcd"{t.Fatal(err)}
}
