package main
import("testing";"strings")
func TestWorkspacePaths(t *testing.T){for _,n:=range []string{"../escape","a/b","UPPER",""}{if _,e:=workspacePath("root",n);e==nil{t.Fatal(n)}};if _,e:=workspacePath("root","shop-a");e!=nil{t.Fatal(e)};t.Setenv("AI_API_KEY","private-test");t.Setenv("APP_KEY","private-test");t.Setenv("DATABASE_URL","private-test");for _,v:=range workspaceEnv("root"){if strings.Contains(v,"private-test"){t.Fatal("inherited tenant secret")}}}
