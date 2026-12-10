package integrations
import("context";"crypto/rand";"crypto/sha256";"encoding/base64";"encoding/json";"errors";"io";"net/http";"net/url";"strings";"time";"go.laravel.com/cache";"go.laravel.com/crypt";"go.laravel.com/db")
type OAuthConfig struct{Mode string `json:"mode"`;AuthorizationURL string `json:"authorization_url"`;TokenURL string `json:"token_url"`;ClientID string `json:"client_id"`;ClientSecret string `json:"client_secret,omitempty"`;HasSecret bool `json:"has_secret,omitempty"`;ClearSecret bool `json:"clear_secret,omitempty"`;RedirectURI string `json:"redirect_uri"`;Scope string `json:"scope"`}
type oauthRow struct{ToolID,Revision,Ciphertext string;ExpiresAt time.Time}
type oauthToken struct{Access string `json:"access_token"`;Refresh string `json:"refresh_token"`;Type string `json:"token_type"`;ExpiresIn int `json:"expires_in"`}
func fixedHTTPS(raw string)bool{u,e:=url.Parse(raw);return e==nil&&u.Scheme=="https"&&u.Hostname()!=""&&u.User==nil&&u.RawQuery==""&&u.Fragment==""&&(u.Port()==""||u.Port()=="443")&&len(raw)<=2048}
func(c OAuthConfig) Validate()error{
 if c.Mode!="authorization_code"&&c.Mode!="client_credentials"{return errors.New("unsupported OAuth grant")}
 if !fixedHTTPS(c.TokenURL)||c.ClientID==""||len(c.ClientID)>512||len(c.ClientSecret)>4096||len(c.Scope)>1000{return errors.New("invalid OAuth client configuration")}
 if c.Mode=="client_credentials"&&c.ClientSecret==""{return errors.New("client credentials require secret")}
 if c.Mode=="authorization_code"{u,e:=url.Parse(c.RedirectURI);if !fixedHTTPS(c.AuthorizationURL)||e!=nil||u.Hostname()==""||u.User!=nil||u.RawQuery!=""||u.Fragment!=""||u.Path!="/admin/tools/oauth/callback"||!(u.Scheme=="https"||u.Scheme=="http"&&(u.Hostname()=="localhost"||u.Hostname()=="127.0.0.1")){return errors.New("invalid OAuth authorization or callback URL")}}
 return nil
}
func(c OAuthConfig) sameClient(v OAuthConfig)bool{return c.Mode==v.Mode&&c.AuthorizationURL==v.AuthorizationURL&&c.TokenURL==v.TokenURL&&c.ClientID==v.ClientID&&c.RedirectURI==v.RedirectURI&&c.Scope==v.Scope}
func secretString()(string,error){b:=make([]byte,32);if _,e:=rand.Read(b);e!=nil{return "",e};return base64.RawURLEncoding.EncodeToString(b),nil}
func BeginOAuth(ctx context.Context,id string)(string,error){
 entry,e:=get(ctx,id);if e!=nil{return "",e};c:=entry.Tool.OAuth;if c==nil||c.Mode!="authorization_code"||c.Validate()!=nil{return "",errors.New("save authorization-code settings first")}
 state,e:=secretString();if e!=nil{return "",e};verifier,e:=secretString();if e!=nil{return "",e};sealed,e:=crypt.EncryptString(ctx,verifier);if e!=nil{return "",e}
 now:=time.Now().UTC();if _,e=db.Exec(ctx,"delete from chichi_oauth_states where expires_at<? or tool_id=?",now,id);e!=nil{return "",e}
 if _,e=db.Exec(ctx,"insert into chichi_oauth_states (state_hash,tool_id,revision,ciphertext,expires_at) values (?,?,?,?,?)",Digest(state),id,entry.Revision,sealed,now.Add(10*time.Minute));e!=nil{return "",e}
 u,_:=url.Parse(c.AuthorizationURL);q:=u.Query();q.Set("response_type","code");q.Set("client_id",c.ClientID);q.Set("redirect_uri",c.RedirectURI);q.Set("state",state);h:=sha256.Sum256([]byte(verifier));q.Set("code_challenge",base64.RawURLEncoding.EncodeToString(h[:]));q.Set("code_challenge_method","S256");if c.Scope!=""{q.Set("scope",c.Scope)};u.RawQuery=q.Encode();return u.String(),nil
}
func CompleteOAuth(ctx context.Context,state,code string)error{
 if len(state)!=43||code==""||len(code)>4096{return errors.New("invalid OAuth callback")}
 hash:=Digest(state);rows,e:=db.Select[oauthRow](ctx,"select tool_id,revision,ciphertext,expires_at from chichi_oauth_states where state_hash=?",hash);if e!=nil||len(rows)!=1{return errors.New("OAuth state unavailable")};row:=rows[0]
 res,e:=db.Exec(ctx,"delete from chichi_oauth_states where state_hash=? and expires_at>?",hash,time.Now().UTC());if e!=nil{return e};n,e:=res.RowsAffected();if e!=nil||n!=1{return errors.New("expired or used OAuth state")}
 entry,e:=get(ctx,row.ToolID);if e!=nil||entry.Revision!=row.Revision||entry.Tool.OAuth==nil{return errors.New("tool settings changed")}
 c:=entry.Tool.OAuth;verifier,e:=crypt.DecryptString(ctx,row.Ciphertext);if e!=nil{return e}
 form:=url.Values{"grant_type":{"authorization_code"},"code":{code},"redirect_uri":{c.RedirectURI},"code_verifier":{verifier}}
 token,e:=exchange(ctx,*c,form);if e!=nil{return e};return storeOAuth(ctx,entry,token)
}
func exchange(ctx context.Context,c OAuthConfig,form url.Values)(oauthToken,error){
 var out oauthToken;if e:=c.Validate();e!=nil{return out,e};form.Set("client_id",c.ClientID)
 req,e:=http.NewRequestWithContext(ctx,"POST",c.TokenURL,strings.NewReader(form.Encode()));if e!=nil{return out,e};req.Header.Set("Content-Type","application/x-www-form-urlencoded");req.Header.Set("Accept","application/json");if c.ClientSecret!=""{req.SetBasicAuth(url.QueryEscape(c.ClientID),url.QueryEscape(c.ClientSecret))}
 res,e:=safeClient().Do(req);if e!=nil{return out,errors.New("OAuth exchange failed")};defer res.Body.Close();raw,e:=io.ReadAll(io.LimitReader(res.Body,65537));if e!=nil||len(raw)>65536||res.StatusCode!=200||json.Unmarshal(raw,&out)!=nil||out.Access==""||len(out.Access)>8192||len(out.Refresh)>8192||!strings.EqualFold(out.Type,"bearer"){return oauthToken{},errors.New("invalid OAuth token response")};if out.ExpiresIn<=0{out.ExpiresIn=300};if out.ExpiresIn>86400{out.ExpiresIn=86400};return out,nil
}
func storeOAuth(ctx context.Context,entry Entry,t oauthToken)error{
 // A configuration revision is a credential boundary. Never reuse tokens after a tool edit.
 current,e:=get(ctx,entry.ID);if e!=nil||current.Revision!=entry.Revision{return errors.New("OAuth configuration changed")}
 raw,e:=json.Marshal(t);if e!=nil{return e};sealed,e:=crypt.EncryptString(ctx,string(raw));if e!=nil{return e}
 _,e=db.Table("chichi_oauth_tokens").Upsert(ctx,[]db.Values{{"tool_id":entry.ID,"revision":entry.Revision,"ciphertext":sealed,"expires_at":time.Now().UTC().Add(time.Duration(t.ExpiresIn)*time.Second)}},[]string{"tool_id"},[]string{"revision","ciphertext","expires_at"});return e
}
func authorizedTool(ctx context.Context,entry Entry)(Tool,error){
 t:=entry.Tool;if t.OAuth==nil{return t,nil};c:=*t.OAuth
 acquired,e:=cache.Lock("chichi:oauth:"+entry.ID,30*time.Second).Run(ctx,func(ctx context.Context)error{
  rows,e:=db.Select[oauthRow](ctx,"select tool_id,revision,ciphertext,expires_at from chichi_oauth_tokens where tool_id=? and revision=?",entry.ID,entry.Revision);if e!=nil{return e};var old oauthToken
  if len(rows)==1{raw,e:=crypt.DecryptString(ctx,rows[0].Ciphertext);if e!=nil{return e};if e=json.Unmarshal([]byte(raw),&old);e!=nil{return e};if old.Access!=""&&rows[0].ExpiresAt.After(time.Now().UTC().Add(45*time.Second)){t.Token=old.Access;return nil}}
  form:=url.Values{};if c.Mode=="client_credentials"{form.Set("grant_type","client_credentials");if c.Scope!=""{form.Set("scope",c.Scope)}}else{if old.Refresh==""{return errors.New("OAuth authorization required")};form.Set("grant_type","refresh_token");form.Set("refresh_token",old.Refresh)}
  next,e:=exchange(ctx,c,form);if e!=nil{return e};if next.Refresh==""{next.Refresh=old.Refresh};if e=storeOAuth(ctx,entry,next);e!=nil{return e};t.Token=next.Access;return nil
 });if e!=nil{return t,e};if !acquired{return t,errors.New("OAuth authorization busy")};return t,nil
}
