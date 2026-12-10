package main

import (
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestSyncProfile(t *testing.T) {
 for _, tc := range []struct {
  name string
  desired []string
  initial []string
  failAdd bool
  other bool
  badAction bool
  wantOK bool
  adds, deletes int
 }{
  {"unchanged", []string{"*.example.com"}, []string{"*.example.com"}, false,false,false,true,0,0},
  {"add", []string{"a.example","b.example"}, []string{"a.example"},false,false,false,true,1,0},
  {"remove", []string{"a.example"}, []string{"a.example","*.old.example"},false,false,false,true,0,1},
  {"empty", nil, []string{"a.example"},false,false,false,false,0,0},
  {"failed add preserves old", []string{"b.example"}, []string{"a.example"},true,false,false,false,1,0},
  {"other folder preserved", []string{"b.example"}, []string{"a.example"},false,true,false,false,0,0},
  {"wrong action prevents pruning", []string{"a.example"}, []string{"a.example","old.example"},false,false,true,false,0,0},
 } {
  t.Run(tc.name,func(t *testing.T){
   current:=map[string]Rule{}
   action:=Action{Do:1,Status:1}
   for _, h:=range tc.initial { a:=action; if tc.badAction {a.Do=0}; current[h]=Rule{PK:h,Action:&a} }
   adds,deletes:=0,0
   server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
    w.Header().Set("Content-Type","application/json")
    emit:=func(v any){if err:=json.NewEncoder(w).Encode(v);err!=nil{t.Error(err)}}
    switch {
    case r.URL.Path=="/source":
     rules:=[]Rule{};for _,h:=range tc.desired{rules=append(rules,Rule{PK:h})}
     emit(FolderData{Group:Group{Group:"Referral",Action:action},Rules:rules})
    case r.Method=="GET" && r.URL.Path=="/profiles/test/groups":
     groups:=[]map[string]any{{"PK":57,"group":"Referral","action":action}}
     if tc.other {groups=append(groups,map[string]any{"PK":58,"group":"Personal"})}
     emit(map[string]any{"success":true,"body":map[string]any{"groups":groups}})
    case r.Method=="GET" && strings.HasPrefix(r.URL.Path,"/profiles/test/rules"):
     rules:=[]Rule{}
     if r.URL.Path=="/profiles/test/rules/57"{for _,v:=range current{rules=append(rules,v)}}
     if r.URL.Path=="/profiles/test/rules/58"{rules=append(rules,Rule{PK:"b.example",Action:&action})}
     emit(map[string]any{"success":true,"body":map[string]any{"rules":rules}})
    case r.Method=="POST" && r.URL.Path=="/profiles/test/rules":
     adds++
     if tc.failAdd {emit(map[string]any{"success":false});return}
     if err:=r.ParseForm();err!=nil{t.Error(err)}
     for k,v:=range r.PostForm{if strings.HasPrefix(k,"hostnames["){for _,h:=range v{current[h]=Rule{PK:h,Action:&action}}}}
     emit(map[string]any{"success":true})
    case r.Method=="DELETE" && strings.HasPrefix(r.URL.Path,"/profiles/test/rules/"):
     deletes++
     delete(current,strings.TrimPrefix(r.URL.Path,"/profiles/test/rules/"))
     emit(map[string]any{"success":true})
    default:
     t.Errorf("unexpected request %s %s",r.Method,r.URL.Path)
     http.Error(w,"unexpected",400)
    }
   }))
   defer server.Close()
   oldBase,oldURLs,oldAPI,oldGH,oldCache:=APIBase,FolderURLs,apiClient,ghClient,cache
   defer func(){APIBase,FolderURLs,apiClient,ghClient,cache=oldBase,oldURLs,oldAPI,oldGH,oldCache}()
   APIBase=server.URL+"/profiles";FolderURLs=[]string{server.URL+"/source"};apiClient=server.Client();ghClient=server.Client();cache=make(map[string]FolderData)
   got:=syncProfile("test")
   if got.Success!=tc.wantOK || adds!=tc.adds || deletes!=tc.deletes {t.Fatalf("success=%v adds=%d deletes=%d; want %v %d %d",got.Success,adds,deletes,tc.wantOK,tc.adds,tc.deletes)}
   if !tc.wantOK {for _,h:=range tc.initial{if _,ok:=current[h];!ok{t.Fatalf("lost existing rule %s",h)}}}
  })
 }
}

func TestCheckMutation(t *testing.T){
 for _,body:=range []string{`{"success":false}`,`{}`,`invalid`}{
  r:=&http.Response{Body:ioNopCloser{strings.NewReader(body)}}
  if checkMutation(r)==nil{t.Fatalf("accepted %s",body)}
 }
}
type ioNopCloser struct{*strings.Reader}
func (ioNopCloser) Close()error{return nil}
