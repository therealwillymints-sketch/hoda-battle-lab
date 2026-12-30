package main
import ("testing"; "context")
func TestPortfolioCoverage(t *testing.T){
 cells:=[][]MatrixCell{{{Attack:90,Trials:100},{Attack:10,Trials:100}},{{Attack:20,Trials:100},{Attack:95,Trials:100}},{{Attack:70,Trials:100},{Attack:70,Trials:100}}}
 p,score:=choosePortfolio(cells,2);if len(p)!=2||p[0]!=2||p[1]!=1||score!=.825{t.Fatalf("unexpected greedy selection %v %v",p,score)}
}
func TestGearEligibility(t *testing.T){
 c:=Card{Groups:[]string{"Chantry"},Faction:"White/Blue"}
 g:=GearItem{Categories:[]GearCategory{{"group","Chantry"},{"faction","Red"}}}
 if !eligible(g,c){t.Fatal("OR category rejected")};g.All=true;if eligible(g,c){t.Fatal("AND category accepted")}
}
func TestLabGearAndMatrixSmoke(t *testing.T){
 e:=qaLoad(t)
 var a,b Team
 lookup:=map[string]int{};for i,c:=range e.Cards{lookup[c.ID]=i}
 for j,id:=range []string{"UNIT_DUKEANTOINEOFWYCOME","UNIT_LADYSEEKERCASSANDRA","UNIT_DIVINEVIVIENNE","UNIT_ADVISORLELIANA","UNIT_DRAGONMORRIGAN"}{v,ok:=lookup[id];if !ok{t.Skip("hero missing from catalog")};a[j]=v}
 for j,id:=range []string{"UNIT_ADVISORLELIANA","UNIT_ADVISORLELIANA","UNIT_DIVINEVIVIENNE","UNIT_DIVINEVIVIENNE","UNIT_DRAGONMORRIGAN"}{b[j]=lookup[id]}
 r:=MatrixRequest{Teams:[]Build{{Label:"A",Team:a,Auto:true}},Opponents:[]Build{{Label:"B",Team:b,Auto:true}},Trials:20,Workers:2,Seed:2026,Slots:1}
 got,err:=e.matrix(context.Background(),r);if err!=nil{t.Fatal(err)}
 if got.Battles!=80||len(got.Cells)!=1||got.Cells[0][0].Trials!=20||got.Validation<0||got.Validation>1{t.Fatal(got)}
}
