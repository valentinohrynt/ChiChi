package automation
import("errors";"app/services/crm";"app/services/integrations")
type Node struct{
 ID string `json:"id"`;Kind string `json:"kind"`;Action string `json:"action"`;Value string `json:"value"`;Next string `json:"next"`;Yes string `json:"yes"`;No string `json:"no"`;X int `json:"x"`;Y int `json:"y"`
}
func(r Rule) AllSteps()[]Step{out:=append([]Step{},r.Steps...);for _,n:=range r.Nodes{if n.Kind=="action"{out=append(out,Step{n.Action,n.Value})}};return out}
func(r Rule) validateGraph()error{
 if len(r.Nodes)==0{if r.Start!=""{return errors.New("unexpected graph entry")};return nil}
 if len(r.Steps)!=0||len(r.Nodes)>20||r.Start==""{return errors.New("graph requires one entry and no sequential steps")}
 nodes:=map[string]Node{}
 for _,n:=range r.Nodes{if !integrations.IDPattern.MatchString(n.ID)||n.X<0||n.X>4000||n.Y<0||n.Y>4000{return errors.New("invalid graph node")};if _,ok:=nodes[n.ID];ok{return errors.New("duplicate node")};nodes[n.ID]=n
 switch n.Kind{case "action":if n.Yes!=""||n.No!=""{return errors.New("invalid action edges")}
 case "condition":if n.Next!=""||n.Yes==""||n.No==""{return errors.New("condition requires yes and no branches")};switch n.Action{case "label":if !crm.ValidLabel(n.Value){return errors.New("invalid label")};case "stage":if !crm.ValidStage(n.Value){return errors.New("invalid stage")};case "gateway":if n.Value==""||len(n.Value)>64{return errors.New("invalid gateway")};case "media":if r.Trigger!="incoming"{return errors.New("media requires incoming trigger")};switch n.Value{case "text","image","audio","document","video":default:return errors.New("invalid media")};default:return errors.New("unknown condition")}
 case "end":if n.Next!=""||n.Yes!=""||n.No!=""||n.Action!=""||n.Value!=""{return errors.New("end has no action or edges")}
 default:return errors.New("unknown node kind")}
 }
 color:=map[string]int{};var visit func(string)error
 visit=func(id string)error{if id==""{return nil};n,ok:=nodes[id];if !ok{return errors.New("dangling graph edge")};if color[id]==1{return errors.New("graph cycle")};if color[id]==2{return nil};color[id]=1;for _,edge:=range []string{n.Next,n.Yes,n.No}{if e:=visit(edge);e!=nil{return e}};color[id]=2;return nil}
 if e:=visit(r.Start);e!=nil{return e};if len(color)!=len(nodes){return errors.New("unreachable graph node")};return nil
}
func graphMatch(n Node,c crm.Contact,ev Event)bool{switch n.Action{case "label":return crm.HasLabel(c,n.Value);case "stage":return c.Stage==n.Value;case "gateway":return ev.Gateway==n.Value;case "media":m:=ev.Media;if m==""{m="text"};return m==n.Value};return false}
func(r Rule) Evaluate(c crm.Contact,ev Event)(crm.Profile,string,string,bool,[]string){
 if len(r.Nodes)==0{p,s,o,h:=apply(r,c);return p,s,o,h,nil}
 nodes:=map[string]Node{};for _,n:=range r.Nodes{nodes[n.ID]=n};id:=r.Start;path:=[]string{};hold:=false
 c.Profile.Labels=append([]string{},c.Profile.Labels...)
 for i:=0;i<20&&id!="";i++{n,ok:=nodes[id];if !ok{break};path=append(path,id);switch n.Kind{case "end":id="";case "condition":if graphMatch(n,c,ev){id=n.Yes}else{id=n.No};case "action":p,s,o,h:=apply(Rule{Steps:[]Step{{n.Action,n.Value}}},c);c.Profile=p;c.Stage=s;c.Assignee=&o;hold=hold||h;id=n.Next;default:id=""}}
 return c.Profile,c.Stage,crm.Assigned(c),hold,path
}
