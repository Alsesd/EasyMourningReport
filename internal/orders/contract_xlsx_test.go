package orders

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"legkyi/internal/core"
)

// exampleOrder is the owner's example contract (the services and the sum of the filled form).
func exampleOrder() orderDTO {
	items := []itemDTO{}
	for _, it := range []Item{{Name: "Оформлення договору замовлення", UnitPriceCents: 3400, Quantity: 1, Kind: core.ProductService},
		{Name: "Копка могили вручну понад 1,6 м.", UnitPriceCents: 385100, Quantity: 1, Kind: core.ProductService},
		{Name: "Автокатафалк", UnitPriceCents: 365600, Quantity: 1, Kind: core.ProductService}} {
		items = append(items, itemDTO{Item: it, SumCents: it.Sum()})
	}
	placed := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC).Unix()
	return orderDTO{ID: 42, Status: Placed, ServiceDate: "2026-10-17", Deceased: "Петренко Олена Іванівна", PlacedAt: placed,
		Booking: Booking{Ritual: &RitualPick{PlaceID: 1, Start: "15:00"}},
		Details: Details{ContractNo: "1335", Customer: "Коваль Марина Олександрівна", Certificate: "1-СР №000000", Cemetery: "9",
			Payment: "cash", ReceiptNo: "17", ReceiptDate: "2026-11-03", Signer: "Т.П.Люлько", Ribbons: []string{"Від дітей", "Від колег"}},
		Items: items, SumCents: 754100,
		Transport: &transportDTO{Ritual: &placeDTO{PlaceID: 1, Name: "МОРГ СМЕ", Start: "15:00"}}}
}

func readContract(t *testing.T, data []byte) (*excelize.File, func(string) string) {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return f, func(cell string) string {
		v, err := f.GetCellValue("Договір", cell)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestContractXLSX(t *testing.T) {
	a := &api{core.Services{}}
	data, err := a.contractXLSX(exampleOrder())
	if err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("CONTRACT_XLSX_OUT"); path != "" { // to look at the file by hand
		_ = os.WriteFile(path, data, 0o600)
	}
	f, cell := readContract(t, data)
	defer f.Close()
	if tag := cell("E1"); tag != "" {
		t.Errorf("an order without a provider is tagged %q", tag)
	}
	for ref, want := range map[string]string{
		"A2": "ДОГОВІР-ЗАМОВЛЕННЯ №", "J2": "1335", "D6": "Коваль Марина Олександрівна", "A9": "Петренко Олена Іванівна",
		"A11": "1-СР №000000", "C13": "9", "B16": "", "E16": "17", "I16": "10", "N16": "2026 року",
		"A17": "        Розмір могили: стандартний.", "A18": "        Вид поховання: закопування в могилі труни з тілом померлого.",
		"A23": "1.", "B23": "Оформлення договору замовлення", "F23": "1", "A42": "20.", "B26": "", "B43": "Всього:",
		"A51": "МОРГ СМЕ", "B52": "15-00", "E52": "17", "I52": "10", // п. 5 from the ritual
		"A56": "1. Від дітей\n2. Від колег", "E71": "17", "I71": "3", "K71": "11", "E74": "«3", "G74": "11",
		"E82": "Т.П.Люлько", "E80": "Коваль Марина Олександрівна",
	} {
		if got := cell(ref); got != want {
			t.Errorf("%s: %q, want %q", ref, got, want)
		}
	}
	if got := cell("M43"); got != "7,541.00" && got != "7541.00" && got != "7 541,00" {
		t.Errorf("total: %q", got)
	}
	if got := cell("D68"); !strings.HasSuffix(got, "(сім тисяч п’ятсот сорок одна грн 00 коп.)") {
		t.Errorf("sum in words: %q", got)
	}
	if contractFileName(exampleOrder()) != "dogovir-1335.xlsx" {
		t.Error(contractFileName(exampleOrder()))
	}
}

func TestContractXLSXLongTableAndDraft(t *testing.T) {
	o := exampleOrder()
	o.Status, o.PlacedAt, o.Details = Draft, 0, Details{GraveSize: "дитячий"}
	for range 22 {
		o.Items = append(o.Items, itemDTO{Item: Item{Name: "Вінок", UnitPriceCents: 13500, Quantity: 1}, SumCents: 13500})
	}
	a := &api{core.Services{}}
	data, err := a.contractXLSX(o)
	if err != nil {
		t.Fatal(err)
	}
	f, cell := readContract(t, data)
	defer f.Close()
	// 25 lines: the table grows by 5 rows and everything below moves down with it.
	for ref, want := range map[string]string{"A1": "ЧЕРНЕТКА — не оформлено", "A47": "25.", "B48": "Всього:", "A17": "        Розмір могили: дитячий.",
		"E79": "«", "J79": "20___ року", "A87": "Виконавець"} {
		if got := cell(ref); got != want {
			t.Errorf("%s: %q, want %q", ref, got, want)
		}
	}
	if contractFileName(o) != "dogovir-42.xlsx" {
		t.Error(contractFileName(o))
	}
}

func TestContractXLSXNamesTheProviderOnTop(t *testing.T) {
	d := exampleOrder()
	d.Details.Provider = "Служба «Спокій»"
	data, err := (&api{core.Services{}}).contractXLSX(d)
	if err != nil {
		t.Fatal(err)
	}
	f, cell := readContract(t, data)
	defer f.Close()
	if cell("E1") != "Служба «Спокій»" || cell("J2") != "1335" {
		t.Fatalf("top of the contract: %q, %q", cell("E1"), cell("J2"))
	}
}

// Without a hall of ours п. 5 is the typed address; its time, when left empty, is the burial's (as in the owner's example).
func TestContractXLSXArrivalWithoutAHall(t *testing.T) {
	d := exampleOrder()
	d.Booking, d.Transport = Booking{}, nil
	d.Details.ServiceAddress, d.Details.BurialTime = "МОРГ СМЕ", "15:00"
	data, err := (&api{core.Services{}}).contractXLSX(d)
	if err != nil {
		t.Fatal(err)
	}
	f, cell := readContract(t, data)
	defer f.Close()
	if cell("B16") != "15-00" || cell("A51") != "МОРГ СМЕ" || cell("B52") != "15-00" || cell("E52") != "17" {
		t.Fatalf("arrival: %q %q %q %q", cell("B16"), cell("A51"), cell("B52"), cell("E52"))
	}
}

// The paper has one line for the certificate and who issued it, and no place for what only the desk needs.
func TestContractXLSXKeepsTheDesksOwnFieldsOut(t *testing.T) {
	d := exampleOrder()
	d.Details.CertificateIssuer = "Перший ВДРАЦС"
	d.Details.DeathCause, d.Details.Contact, d.Details.ContactReserve, d.Details.Address = "таємна причина", "067 000", "050 000", "вул. Таємна, 1"
	data, err := (&api{core.Services{}}).contractXLSX(d)
	if err != nil {
		t.Fatal(err)
	}
	f, cell := readContract(t, data)
	defer f.Close()
	if got := cell("A11"); got != "1-СР №000000, Перший ВДРАЦС" {
		t.Fatalf("certificate: %q", got)
	}
	rows, err := f.GetRows("Договір")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		for _, v := range r {
			for _, secret := range []string{"таємна причина", "067 000", "050 000", "Таємна, 1"} {
				if strings.Contains(v, secret) {
					t.Errorf("printed: %q", v)
				}
			}
		}
	}
}
