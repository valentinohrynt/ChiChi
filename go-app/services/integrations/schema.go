package integrations
import("bytes";"encoding/json";"errors";"math";"strconv";"strings")
func schemaMap(raw json.RawMessage)(map[string]any,error){
 if len(raw)==0||len(raw)>12000{return nil,errors.New("invalid custom schema size")}
 var obj map[string]any;if json.Unmarshal(raw,&obj)!=nil||obj==nil||obj["type"]!="object"{return nil,errors.New("schema root must be object")};n:=0;if e:=validateSchema(obj,0,&n);e!=nil{return nil,e};return obj,nil
}
func validateSchema(s map[string]any,depth int,n *int)error{
 *n++;if depth>5||*n>40{return errors.New("schema complexity limit")}
 typ,ok:=s["type"].(string);if !ok{return errors.New("schema type required")}
 for k,v:=range s{switch k{case "type":case "description","title":x,ok:=v.(string);if !ok||len(x)>700{return errors.New("invalid schema description")}
 case "properties","required","additionalProperties":if typ!="object"{return errors.New("object keyword on scalar")}
 case "items":if typ!="array"{return errors.New("items keyword on scalar")}
 case "enum":if typ!="string"&&typ!="integer"&&typ!="number"&&typ!="boolean"{return errors.New("scalar enum only")};items,ok:=v.([]any);if !ok||len(items)==0||len(items)>30{return errors.New("invalid enum")};for _,item:=range items{if !scalarValid(typ,item){return errors.New("invalid enum value")}}
 default:return errors.New("unsupported schema keyword: "+k)}}
 switch typ{case "object":
  props,ok:=s["properties"].(map[string]any);req,ok2:=s["required"].([]any);if !ok||!ok2||s["additionalProperties"]!=false||len(props)>12||len(req)!=len(props){return errors.New("closed object with all required properties needed")};seen:=map[string]bool{};for _,x:=range req{k,ok:=x.(string);if !ok||seen[k]||!fieldPattern.MatchString(k){return errors.New("invalid required property")};seen[k]=true;v,ok:=props[k].(map[string]any);if !ok{return errors.New("missing property schema")};if e:=validateSchema(v,depth+1,n);e!=nil{return e}}
 case "array":items,ok:=s["items"].(map[string]any);if !ok{return errors.New("array items required")};return validateSchema(items,depth+1,n)
 case "string","boolean","integer","number":default:return errors.New("unsupported schema type")
 };return nil
}
func scalarValid(typ string,v any)bool{switch typ{case "string":s,ok:=v.(string);return ok&&len(s)<=1000;case "boolean":_,ok:=v.(bool);return ok;case "integer","number":var f float64;switch x:=v.(type){case float64:f=x;case json.Number:var e error;f,e=strconv.ParseFloat(string(x),64);if e!=nil{return false};default:return false};return !math.IsNaN(f)&&!math.IsInf(f,0)&&math.Abs(f)<=1e9&&(typ!="integer"||math.Trunc(f)==f)};return false}
func matchValue(s map[string]any,v any)bool{
 typ,_:=s["type"].(string);switch typ{case "object":obj,ok:=v.(map[string]any);if !ok{return false};props:=s["properties"].(map[string]any);if len(obj)!=len(props){return false};for k,p:=range props{x,ok:=obj[k];if !ok||!matchValue(p.(map[string]any),x){return false}};return true
 case "array":items,ok:=v.([]any);if !ok||len(items)>20{return false};for _,x:=range items{if !matchValue(s["items"].(map[string]any),x){return false}};return true
 default:if !scalarValid(typ,v){return false};if en,ok:=s["enum"].([]any);ok{b,_:=json.Marshal(v);for _,x:=range en{a,_:=json.Marshal(x);if bytes.Equal(a,b){return true}};return false};return true}
}
func schemaArgs(schema json.RawMessage,raw json.RawMessage)(map[string]any,error){s,e:=schemaMap(schema);if e!=nil{return nil,e};var args map[string]any;d:=json.NewDecoder(strings.NewReader(string(raw)));if d.Decode(&args)!=nil||!json.Valid(raw)||args==nil||!matchValue(s,args){return nil,errors.New("arguments violate approved schema")};return args,nil}
