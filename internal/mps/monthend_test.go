package mps

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func monthEndTestWeeks() []Week {
	return []Week{
		{Code: "2645", Start: MonthEndDate(2026, 11, 2)},
		{Code: "2646", Start: MonthEndDate(2026, 11, 9)},
		{Code: "2647", Start: MonthEndDate(2026, 11, 16)},
		{Code: "2648", Start: MonthEndDate(2026, 11, 23)},
		{Code: "2649", Start: MonthEndDate(2026, 11, 30)},
		{Code: "2650", Start: MonthEndDate(2026, 12, 7)},
		{Code: "2651", Start: MonthEndDate(2026, 12, 14)},
		{Code: "2652", Start: MonthEndDate(2026, 12, 21)},
		{Code: "2653", Start: MonthEndDate(2026, 12, 28)},
		{Code: "2701", Start: MonthEndDate(2027, 1, 4)},
	}
}

func monthEndTestRows(item string) []ExportRow {
	values := map[string][]any{}
	for i, f := range MonthEndFields {
		rowVals := make([]any, 10)
		for j := range rowVals {
			switch f {
			case "CalcOH":
				rowVals[j] = float64((j + 1) * 10)
			case "SchedRcpts":
				rowVals[j] = float64(j + 1)
			case "DeployIn":
				rowVals[j] = float64(j + 2)
			default:
				rowVals[j] = float64(i*100 + j)
			}
		}
		values[f] = rowVals
	}
	rows := make([]ExportRow, 0, len(MonthEndFields))
	for _, f := range MonthEndFields {
		var idx [IndexCols]string
		idx[0], idx[1], idx[2] = "P5", "P4", "P3"
		idx[3], idx[4], idx[5] = "P2", "P1", "MFG"
		idx[6], idx[7], idx[8] = "CLASS", "DESCR", item
		idx[9], idx[10] = "US", "EU"
		idx[11], idx[12], idx[13] = "WH_CNB", "BO", "OH"
		idx[14] = f
		rows = append(rows, ExportRow{Index: idx, Weeks: values[f]})
	}
	return rows
}

func TestLastMondayColumns(t *testing.T) {
	got := LastMondayColumns(monthEndTestWeeks())
	want := []int{4, 8}
	if len(got) != len(want) {
		t.Fatalf("columns = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("columns = %v, want %v", got, want)
		}
	}
}

func TestFiscalMonthEndColumns(t *testing.T) {
	got := FiscalMonthEndColumns(monthEndTestWeeks())
	want := []int{2, 8}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("columns = %v, want %v", got, want)
	}
}

func TestFiscalMonthEndColumnsMatchWeek46Sample(t *testing.T) {
	weeks := make([]Week, 0, 26)
	starts := []string{
		"2026-11-09", "2026-11-16", "2026-11-23", "2026-11-30", "2026-12-07",
		"2026-12-14", "2026-12-21", "2026-12-28", "2027-01-04", "2027-01-11",
		"2027-01-18", "2027-01-25", "2027-02-01", "2027-02-08", "2027-02-15",
		"2027-02-22", "2027-03-01", "2027-03-08", "2027-03-15", "2027-03-22",
		"2027-03-29", "2027-04-05", "2027-04-12", "2027-04-19", "2027-04-26",
		"2027-05-03",
	}
	for i, s := range starts {
		d, _ := time.Parse("2006-01-02", s)
		weeks = append(weeks, Week{Code: fmt.Sprintf("w%d", i), Start: d})
	}
	got := FiscalMonthEndColumns(weeks)
	want := []int{1, 7, 11, 15, 20, 24}
	if len(got) != len(want) {
		t.Fatalf("columns = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("columns = %v, want %v", got, want)
		}
	}
}

func TestBuildMonthEndAcceptsExistingMonthEndLabels(t *testing.T) {
	rows := monthEndTestRows("I1")
	for i := range rows {
		switch rows[i].Index[14] {
		case "AdjInbound":
			rows[i].Index[14] = "Month End INV"
		case "AdjOutbound":
			rows[i].Index[14] = "Month End INV (Value)"
		}
	}
	cost := 10.0
	sheet, err := BuildMonthEnd(MonthEndInput{
		Weeks:        monthEndTestWeeks(),
		Rows:         rows,
		PriceByItem:  map[string]MonthEndPrice{"I1": {BaseCode: "B1", SapCode: "S1", Category: "C1", StandardCost: &cost}},
		ExchangeRate: 7.1788,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Groups != 1 || sheet.SkippedGroups != 0 || len(sheet.Rows) != 14 {
		t.Fatalf("groups=%d skipped=%d rows=%d", sheet.Groups, sheet.SkippedGroups, len(sheet.Rows))
	}
}

func TestBuildMonthEndCalculatesOnlyMonthEndColumns(t *testing.T) {
	cost := 10.0
	sheet, err := BuildMonthEnd(MonthEndInput{
		Weeks:        monthEndTestWeeks(),
		Rows:         monthEndTestRows("I1"),
		PriceByItem:  map[string]MonthEndPrice{"I1": {BaseCode: "B1", SapCode: "S1", Category: "C1", StandardCost: &cost}},
		ExchangeRate: 7.1788,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Groups != 1 || sheet.MissingPrices != 0 || sheet.SkippedGroups != 0 {
		t.Fatalf("stats = %+v", sheet)
	}
	if len(sheet.Rows) != 14 {
		t.Fatalf("rows = %d", len(sheet.Rows))
	}
	var invRow, valRow *MonthEndRow
	for i := range sheet.Rows {
		switch sheet.Rows[i].Index[17] {
		case "Month End INV":
			invRow = &sheet.Rows[i]
		case "Month End Value":
			valRow = &sheet.Rows[i]
		}
	}
	if invRow == nil || valRow == nil {
		t.Fatal("Month End INV/Value rows missing")
	}
	// At 2647: 30 + 4+5+6 + 5+6+7 = 63; at 2653: 90 + 10 + 11 = 111.
	wantINV := map[int]float64{2: 63, 8: 111}
	for i, want := range wantINV {
		got, ok := invRow.Weeks[i].(float64)
		if !ok || math.Abs(got-want) > 1e-9 {
			t.Errorf("INV[%d] = %v, want %v", i, invRow.Weeks[i], want)
		}
		wantVal := want * 10 / 7.1788
		gotVal, ok := valRow.Weeks[i].(float64)
		if !ok || math.Abs(gotVal-wantVal) > 1e-9 {
			t.Errorf("Value[%d] = %v, want %v", i, valRow.Weeks[i], wantVal)
		}
	}
	for i := range monthEndTestWeeks() {
		if i == 2 || i == 8 {
			continue
		}
		if invRow.Weeks[i] != nil || valRow.Weeks[i] != nil {
			t.Errorf("non month-end column %d should be blank, got %v/%v", i, invRow.Weeks[i], valRow.Weeks[i])
		}
	}
	if math.Abs(sheet.TotalINV[2]-63) > 1e-9 || math.Abs(sheet.TotalINV[8]-111) > 1e-9 {
		t.Errorf("totals = %v", sheet.TotalINV)
	}
	if invRow.Index[9] != "B1" || invRow.Index[10] != "S1" || invRow.Index[11] != "C1" {
		t.Errorf("resolved chain = %v", invRow.Index)
	}
}

func TestBuildMonthEndCountsMissingPriceAndSkippedGroups(t *testing.T) {
	// A complete group without a price row still produces rows with value 0.
	sheet, err := BuildMonthEnd(MonthEndInput{
		Weeks: monthEndTestWeeks(), Rows: monthEndTestRows("I1"), ExchangeRate: 7.1788,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sheet.MissingPrices != 1 || sheet.Groups != 1 {
		t.Fatalf("stats = %+v", sheet)
	}
	for _, row := range sheet.Rows {
		if row.Index[17] != "Month End Value" {
			continue
		}
		for i, v := range row.Weeks {
			if v != nil && v.(float64) != 0 {
				t.Errorf("missing price value[%d] = %v", i, v)
			}
		}
	}

	// A group with only 13 fields is skipped entirely.
	rows := monthEndTestRows("I2")
	sheet, err = BuildMonthEnd(MonthEndInput{Weeks: monthEndTestWeeks(), Rows: rows[:13], ExchangeRate: 7.1788})
	if err != nil {
		t.Fatal(err)
	}
	if sheet.SkippedGroups != 1 || len(sheet.Rows) != 0 {
		t.Fatalf("skipped stats = %+v rows=%d", sheet, len(sheet.Rows))
	}
}

func TestBuildMonthEndDropsZeroAdjDmdGroups(t *testing.T) {
	rows := monthEndTestRows("I1")
	zeroRows := monthEndTestRows("I_ZERO")
	for i := range zeroRows {
		if zeroRows[i].Index[14] == "AdjDmd" {
			for j := range zeroRows[i].Weeks {
				zeroRows[i].Weeks[j] = 0.0
			}
		}
	}
	all := append(rows, zeroRows...)
	sheet, err := BuildMonthEnd(MonthEndInput{
		Weeks:        monthEndTestWeeks(),
		Rows:         all,
		ExchangeRate: 7.1788,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Groups != 1 || sheet.ZeroGroups != 1 || len(sheet.Rows) != 14 {
		t.Fatalf("groups=%d zeroGroups=%d rows=%d", sheet.Groups, sheet.ZeroGroups, len(sheet.Rows))
	}
	for _, r := range sheet.Rows {
		if r.Index[8] == "I_ZERO" {
			t.Fatalf("zero demand group should have been removed")
		}
	}
}

func TestBuildMonthEndFallbackToUSCatalogForSapCategoryAndPrice(t *testing.T) {
	rows := monthEndTestRows("I_UNMATCHED")
	for i := range rows {
		rows[i].Index[9] = "770.123-02" // US CATALOG with hyphen suffix
	}
	cost := 25.0
	sheet, err := BuildMonthEnd(MonthEndInput{
		Weeks: monthEndTestWeeks(),
		Rows:  rows,
		// I_UNMATCHED is not in PriceByItem (or has empty SapCode), but 770.123 is in PriceBySap
		PriceByItem: map[string]MonthEndPrice{
			"I_UNMATCHED": {BaseCode: "BASE_ONLY", SapCode: ""},
		},
		PriceBySap: map[string]MonthEndPrice{
			"770.123": {SapCode: "770.123", Category: "Cat Fallback", StandardCost: &cost},
		},
		ExchangeRate: 5.0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Groups != 1 || sheet.MissingPrices != 0 {
		t.Fatalf("stats = %+v", sheet)
	}
	row0 := sheet.Rows[0]
	if row0.Index[9] != "BASE_ONLY" || row0.Index[10] != "770.123" || row0.Index[11] != "Cat Fallback" {
		t.Fatalf("resolved index = %v", row0.Index)
	}
	// Verify Month End Value used cost=25.0 / rate=5.0 = 5 * INV
	for _, r := range sheet.Rows {
		if r.Index[17] == "Month End Value" {
			// At col 2 (2647), INV = 63, Value = 63 * 25 / 5 = 315
			got, ok := r.Weeks[2].(float64)
			if !ok || math.Abs(got-315) > 1e-9 {
				t.Fatalf("Month End Value[2] = %v, want 315", r.Weeks[2])
			}
		}
	}
}

func TestWriteMonthEndSheetFormattingColorsCommentsAndBorders(t *testing.T) {
	rows := monthEndTestRows("I1")
	for i := range rows {
		switch rows[i].Index[14] {
		case "CalcOH":
			rows[i].CFColors = []string{"#00FF00"}
			rows[i].Comments = CommentMap{16: {Text: "库存批注", Author: "tester"}}
		case "CalcOH2":
			rows[i].CFColors = []string{"#0000FF"}
		case "WOS":
			rows[i].Weeks[0] = 3.456
		}
	}
	cost := 10.0
	sheet, err := BuildMonthEnd(MonthEndInput{
		Weeks:        monthEndTestWeeks(),
		Rows:         rows,
		PriceByItem:  map[string]MonthEndPrice{"I1": {BaseCode: "B1", SapCode: "S1", Category: "C1", StandardCost: &cost}},
		ExchangeRate: 5.0,
	})
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "bundle.xlsx")
	_, err = ExportBundle(BundleInput{
		DestPath: dest,
		MonthEnd: sheet,
		Sheets: []BundleSheet{{
			Name:       "MPS",
			Weeks:      monthEndTestWeeks(),
			IndexNames: []string{"P5", "P4", "P3", "P2", "P1", "MFG", "CLASS", "DESCR", "ITEM", "US", "EU", "LOC", "BO", "OH", "LOC"},
			Rows:       rows,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	f, err := excelize.OpenFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	getStyle := func(sheetName, cell string) *excelize.Style {
		t.Helper()
		sid, err := f.GetCellStyle(sheetName, cell)
		if err != nil {
			t.Fatalf("%s %s style id: %v", sheetName, cell, err)
		}
		st, err := f.GetStyle(sid)
		if err != nil {
			t.Fatalf("%s %s get style: %v", sheetName, cell, err)
		}
		return st
	}

	// 1. Top summary rows (R1, R2 labels and col 2 -> index 2 -> column U = 18+1+2 = 21 -> U1, U2)
	for _, cell := range []string{"R1", "R2"} {
		st := getStyle("Month End", cell)
		if st.Font == nil || !strings.Contains(strings.ToUpper(st.Font.Color), "FF0000") {
			t.Errorf("%s font = %+v, want red", cell, st.Font)
		}
		if st.Fill.Pattern != 0 {
			t.Errorf("%s fill = %+v, want no fill (white background)", cell, st.Fill)
		}
	}
	u1Style := getStyle("Month End", "U1")
	if u1Style.Font == nil || !strings.Contains(strings.ToUpper(u1Style.Font.Color), "FF0000") {
		t.Errorf("U1 font = %+v, want red", u1Style.Font)
	}
	if u1Style.CustomNumFmt == nil || *u1Style.CustomNumFmt != "#,##0" {
		t.Errorf("U1 numFmt = %v, want #,##0", u1Style.CustomNumFmt)
	}
	u2Style := getStyle("Month End", "U2")
	if u2Style.Font == nil || !strings.Contains(strings.ToUpper(u2Style.Font.Color), "FF0000") {
		t.Errorf("U2 font = %+v, want red", u2Style.Font)
	}
	if u2Style.CustomNumFmt == nil || *u2Style.CustomNumFmt != "$#,##0" {
		t.Errorf("U2 numFmt = %v, want $#,##0", u2Style.CustomNumFmt)
	}

	// 2. Data rows: row 6 is AdjDmd, row 11 is Month End INV, row 12 is Month End Value,
	// row 15 is CalcOH, row 16 is CalcOH2, row 18 is WOS, row 19 is BackOrder $
	r11Style := getStyle("Month End", "R11")
	if r11Style.Font == nil || !strings.Contains(strings.ToUpper(r11Style.Font.Color), "FF0000") {
		t.Errorf("R11 (Month End INV label) font = %+v, want red", r11Style.Font)
	}
	u11Style := getStyle("Month End", "U11")
	if u11Style.Font == nil || !strings.Contains(strings.ToUpper(u11Style.Font.Color), "FF0000") || u11Style.CustomNumFmt == nil || *u11Style.CustomNumFmt != "#,##0" {
		t.Errorf("U11 style = %+v, want red #,##0", u11Style)
	}
	r12Style := getStyle("Month End", "R12")
	if r12Style.Font == nil || !strings.Contains(strings.ToUpper(r12Style.Font.Color), "FF0000") {
		t.Errorf("R12 (Month End Value label) font = %+v, want red", r12Style.Font)
	}
	u12Style := getStyle("Month End", "U12")
	if u12Style.Font == nil || !strings.Contains(strings.ToUpper(u12Style.Font.Color), "FF0000") || u12Style.CustomNumFmt == nil || *u12Style.CustomNumFmt != "$#,##0" {
		t.Errorf("U12 style = %+v, want red $#,##0", u12Style)
	}

	// 3. WOS (row 18 on Month End, row 16 on MPS) keeps 1 decimal place
	s18Style := getStyle("Month End", "S18")
	if s18Style.CustomNumFmt == nil || *s18Style.CustomNumFmt != "#,##0.0" {
		t.Errorf("Month End WOS S18 numFmt = %v, want #,##0.0", s18Style.CustomNumFmt)
	}
	p16Style := getStyle("MPS", "P16")
	if p16Style.CustomNumFmt == nil || *p16Style.CustomNumFmt != "#,##0.0" {
		t.Errorf("MPS WOS P16 numFmt = %v, want #,##0.0", p16Style.CustomNumFmt)
	}
	// Regular row (AdjDmd: row 6 on Month End, row 4 on MPS) uses integer format
	s6Style := getStyle("Month End", "S6")
	if s6Style.CustomNumFmt == nil || *s6Style.CustomNumFmt != "#,##0" {
		t.Errorf("Month End AdjDmd S6 numFmt = %v, want #,##0", s6Style.CustomNumFmt)
	}
	p4Style := getStyle("MPS", "P4")
	if p4Style.CustomNumFmt == nil || *p4Style.CustomNumFmt != "#,##0" {
		t.Errorf("MPS AdjDmd P4 numFmt = %v, want #,##0", p4Style.CustomNumFmt)
	}

	// 4. CalcOH (row 15) and CalcOH2 (row 16) colors and comments on Month End
	s15Style := getStyle("Month End", "S15")
	if len(s15Style.Fill.Color) == 0 || !strings.Contains(strings.ToUpper(s15Style.Fill.Color[0]), "00FF00") {
		t.Errorf("Month End CalcOH S15 fill = %+v, want 00FF00", s15Style.Fill)
	}
	s16Style := getStyle("Month End", "S16")
	if len(s16Style.Fill.Color) == 0 || !strings.Contains(strings.ToUpper(s16Style.Fill.Color[0]), "0000FF") {
		t.Errorf("Month End CalcOH2 S16 fill = %+v, want 0000FF", s16Style.Fill)
	}
	comments, err := f.GetComments("Month End")
	if err != nil {
		t.Fatal(err)
	}
	foundComment := false
	for _, c := range comments {
		if c.Cell == "S15" && c.Text == "库存批注" {
			foundComment = true
		}
	}
	if !foundComment {
		t.Errorf("Month End comments = %+v, want S15 库存批注", comments)
	}

	// 5. Borders: every column has vertical left/right borders; horizontal borders
	// only appear after row 5 (between row 5 and row 6) and on BackOrder $ (row 19).
	hasBorder := func(st *excelize.Style, side string) bool {
		for _, b := range st.Border {
			if strings.EqualFold(b.Type, side) && b.Style > 0 {
				return true
			}
		}
		return false
	}
	for _, cell := range []string{"A5", "R5", "S5"} {
		st := getStyle("Month End", cell)
		if !hasBorder(st, "bottom") {
			t.Errorf("Month End spacer %s borders = %+v, want bottom border between row 5 and row 6", cell, st.Border)
		}
	}
	for _, cell := range []string{"A6", "K6", "R11", "S6", "S15", "S18"} {
		st := getStyle("Month End", cell)
		if !hasBorder(st, "left") || !hasBorder(st, "right") {
			t.Errorf("Month End %s borders = %+v, want left and right vertical borders", cell, st.Border)
		}
		if hasBorder(st, "top") || hasBorder(st, "bottom") {
			t.Errorf("Month End %s borders = %+v, want no horizontal borders inside 14-row group", cell, st.Border)
		}
	}
	for _, cell := range []string{"A19", "R19", "S19"} {
		st := getStyle("Month End", cell)
		if !hasBorder(st, "left") || !hasBorder(st, "right") || !hasBorder(st, "bottom") {
			t.Errorf("Month End BackOrder $ %s borders = %+v, want left, right and bottom borders", cell, st.Border)
		}
	}
}
