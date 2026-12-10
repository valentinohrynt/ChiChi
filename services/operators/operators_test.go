package operators
import "testing"
func TestRoleBoundaries(t *testing.T){for _,x:=range []struct{role,method,path string;want bool}{{"viewer","GET","/admin/messages/1",true},{"viewer","POST","/admin/messages/1/control",false},{"support","POST","/admin/messages/1/media",true},{"support","POST","/admin/settings",false},{"publisher","GET","/admin/social",true},{"publisher","GET","/admin/messages/1",false},{"catalog","POST","/admin/catalog",true},{"catalog","POST","/admin/social",false}}{if Allows(x.role,x.method,x.path)!=x.want{t.Fatalf("role %s %s %s",x.role,x.method,x.path)}}}
