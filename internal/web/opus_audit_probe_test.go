package web

import (
 "strconv"
 "testing"
 "time"
)

func TestAuditFreePriceModeChangesReportHistory(t *testing.T) {
 f:=newOrdersFixture(t)
 f.e.addUser("cat", "Каталог", "Catalogue-1x", nil, "platform", "reports.catalog.manage", "reports.review")
 f.e.addUser("rep", "Звіт", "Reporter-a1", &f.orgA, "organisation", "reports.submit")
 admin,rep:=sessionCookie(f.e.login("cat","Catalogue-1x")),sessionCookie(f.e.login("rep","Reporter-a1"))
 p:=f.call(admin,"POST","/api/v1/admin/products",map[string]any{"name":"Synthetic supplement","free_price":true},201)
 today,_:=f.call(rep,"GET","/api/v1/store/reports/"+f.e.now.Format("2006-01")+"/days",nil,200)["today"].(string)
 f.call(rep,"PUT","/api/v1/store/reports/"+today[:7]+"/days/"+today,map[string]any{"action":"submit","quantities":[]map[string]any{{"product_id":num(p["id"]),"price_cents":100,"quantity":500}}},200)
 summary := func() map[string]any {
  s:=f.call(admin,"GET","/api/v1/admin/summary?period="+today[:7],nil,200)
  for _,row:=range s["rows"].([]any) {
    r:=row.(map[string]any); if r["name"]=="Synthetic supplement" && num(r["sum_cents"])==50000 { return r }
  }
  t.Fatalf("missing expected row: %v",s);return nil
 }
 before:=summary()
 if before["free_price"]!=true {t.Fatalf("expected free price before: %v",before)}
 f.call(admin,"PUT","/api/v1/admin/products/"+strconv.Itoa(int(num(p["id"]))),map[string]any{"name":"Synthetic supplement","price":"2.00","active":true,"free_price":false},200)
 after:=summary()
 if after["free_price"]!=true {t.Fatalf("historical amount row changed classification: before=%v after=%v",before,after)}
}

func TestAuditExpiredPushContinuesDelivery(t *testing.T) {
 d:=newDesksWith(t,pushDeps)
 svc:=newPushService(t)
 a:=d.app()
 d.device(d.a,newBrowser(t),svc.srv.URL+"/expired",nil)
 uid:=d.e.userID("desk_a")
 _,err:=d.e.st.W.Exec("UPDATE user_sessions SET expires_at=? WHERE user_id=?", d.e.now.Add(-time.Hour).Unix(),uid)
 if err!=nil {t.Fatal(err)}
 d.notification("desk_a","test","synthetic expired session",d.e.now)
 d.pass(a)
 if len(svc.bodies("/expired"))!=0 {t.Fatalf("expired session still got %d push",len(svc.bodies("/expired")))}
}
