package main
import("testing";"strings";"time";"net";"io")
func TestProbe(t *testing.T){
 for s,w:=range map[string]bool{`{"contents":{"foo":true}}`:true,`{"contents":`:false,`<html>`:false,`{"error":{}}`:false,`{"contents":{}}`:false}{
 if valid(strings.NewReader(s))!=w{t.Fatal(s)}
 }
 if valid(strings.NewReader(`{"contents":{"a":1}}`+strings.Repeat(" ",limit))){t.Fatal("size")}
}
func TestChoice(t *testing.T){
 for _,c:=range []struct{a,b time.Duration;want int}{{12540,15630,0},{12000,10500,0},{12000,7000,3},{0,15000,3},{0,0,0}}{
 if choose(0,[]sample{{0,c.a},{3,c.b}})!=c.want{t.Fatal(c)}
 }
}
func TestRelay(t *testing.T){
 l,err:=net.Listen("tcp",addr(0));if err!=nil{t.Fatal(err)};defer l.Close()
 go func(){c,e:=l.Accept();if e!=nil{return};defer c.Close();io.Copy(c,c)}()
 a,b:=net.Pipe();defer a.Close();go relay(b,0)
 a.SetDeadline(time.Now().Add(5*time.Second));a.Write([]byte("abcd"))
 buf:=make([]byte,4);if _,err=io.ReadFull(a,buf);err!=nil||string(buf)!="abcd"{t.Fatal(err)}
}
