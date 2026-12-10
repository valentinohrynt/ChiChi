package agent

import (
 "context"
 "testing"
)

func TestReviewBlocksDraftBeforeMutation(t *testing.T) {
 for _,decision:=range []string{"allow","deny","uncertain","invalid"} {
  t.Run(decision,func(t *testing.T){
   calls,prepared:=0,0
   opts:=RunOptions{IntentReview:true,Prepare:func(context.Context,RequestArgs)(string,error){prepared++;return "draft",nil},nextCall:func(_ context.Context,_ Config,d *dialogue,defs []definition)(Call,error){
    calls++
    if calls==1{return Call{ID:"draft",Name:"prepare_business_request",Args:[]byte(`{"kind":"checkout","items":[{"sku":"A","quantity":1}],"slot":null}`)},nil}
    if len(defs)!=1||defs[0].Name!="assess_candidate"{t.Fatal("reviewer has business tools")}
    return Call{ID:"review",Name:"assess_candidate",Args:[]byte(`{"decision":"`+decision+`"}`)},nil
   }}
   _,err:=Run(context.Background(),Config{Provider:"openrouter",Key:"test",Model:"vendor/model"},"I want A",nil,"",opts)
   if decision=="allow" {if err!=nil||prepared!=1{t.Fatal(err,prepared)}} else if err!=ErrHumanHandoff||prepared!=0{t.Fatal(err,prepared)}
   if calls!=2{t.Fatal(calls)}
  })
 }
}

func TestReviewerBudgetAndInvalidTool(t *testing.T) {
 calls:=0
 opts:=RunOptions{nextCall:func(context.Context,Config,*dialogue,[]definition)(Call,error){calls++;return Call{ID:"bad",Name:"prepare_business_request",Args:[]byte("{}")},nil}}
 budget:=0
 if reviewDecision(context.Background(),Config{},opts,Profile{},&budget,"intent","buy",nil,nil,RequestArgs{},nil)||calls!=0{t.Fatal("budget exceeded")}
 budget=1
 if reviewDecision(context.Background(),Config{},opts,Profile{},&budget,"intent","buy",nil,nil,RequestArgs{},nil)||budget!=0||calls!=1{t.Fatal("invalid review accepted")}
}

func TestResponseRepairMustBeReviewedAgain(t *testing.T){
 for _,final:=range []string{"allow","deny","uncertain"}{
  t.Run(final,func(t *testing.T){
   calls:=0
   opts:=RunOptions{ResponseReview:true,ResponseRepair:true,nextCall:func(_ context.Context,_ Config,_ *dialogue,defs []definition)(Call,error){
    calls++
    switch calls{
    case 1:return Call{ID:"1",Name:"respond",Args:[]byte(`{"reply":"bad answer"}`)},nil
    case 2:return Call{ID:"2",Name:"assess_candidate",Args:[]byte(`{"decision":"deny"}`)},nil
    case 3:if len(defs)!=1||defs[0].Name!="rewrite_response"{t.Fatal("repair has other tools")};return Call{ID:"3",Name:"rewrite_response",Args:[]byte(`{"reply":"corrected"}`)},nil
    case 4:return Call{ID:"4",Name:"assess_candidate",Args:[]byte(`{"decision":"`+final+`"}`)},nil
    default:t.Fatal("too many calls");return Call{},nil
    }
   }}
   answer,e:=Run(context.Background(),Config{Provider:"openrouter",Key:"test",Model:"vendor/model"},"hello",nil,"",opts)
   if final=="allow"{if answer!="corrected"||e!=nil{t.Fatal(answer,e)}}else if e!=ErrHumanHandoff||answer!=""{t.Fatal(answer,e)}
   if calls!=4{t.Fatal(calls)}
  })
 }
}
