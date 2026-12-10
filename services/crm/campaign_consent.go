package crm
import("context";"errors";"strings";"time";"go.laravel.com/cache";"go.laravel.com/crypt";"go.laravel.com/db")
type CampaignConsent struct{Scope string `json:"scope"`;Allowed bool `json:"allowed"`;UpdatedAt time.Time `json:"updated_at"`}
func HasCampaignConsent(ctx context.Context,scope string)bool{n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_campaign_consents where scope=? and allowed=?",scope,true);return e==nil&&n==1}
func SetCampaignConsent(ctx context.Context,scope,evidence string,allow bool)error{
 if !ValidScope(scope)||len(evidence)>1000||allow&&strings.TrimSpace(evidence)==""{return errors.New("explicit consent evidence required")}
 ok,e:=cache.Lock("chichi:conversation:"+scope,30*time.Second).Run(ctx,func(ctx context.Context)error{n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_contacts where scope=?",scope);if e!=nil||n!=1{return errors.New("save contact first")};return WriteCampaignConsent(ctx,scope,evidence,allow)});if e!=nil{return e};if !ok{return errors.New("conversation busy")};return nil
}
// Caller holds the conversation lock.
func WriteCampaignConsent(ctx context.Context,scope,evidence string,allow bool)error{
 sealed,e:=crypt.EncryptString(ctx,evidence);if e!=nil{return e};now:=time.Now().UTC();_,e=db.Table("chichi_campaign_consents").Upsert(ctx,[]db.Values{{"scope":scope,"allowed":allow,"ciphertext":sealed,"created_at":now,"updated_at":now}},[]string{"scope"},[]string{"allowed","ciphertext","updated_at"});return e
}
func ConsentedContacts(ctx context.Context)([]CampaignConsent,error){return db.Select[CampaignConsent](ctx,"select scope,allowed,updated_at from chichi_campaign_consents where allowed=? order by updated_at desc limit 100",true)}
