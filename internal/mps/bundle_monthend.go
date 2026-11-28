package mps

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

const monthEndRedColor = "FF0000"

// writeMonthEndSheet writes the calculated Month End page. Its layout follows
// the business sample: totals in rows 1/2, header in row 3, dates in row 4,
// spacer row 5, data from row 6, and A..R before the week columns.
func writeMonthEndSheet(f *excelize.File, sheet MonthEndSheet, headerStyle, dateStyle, spacerStyle, dataStyle int) error {
	totalCols := MonthEndIndexCols + len(sheet.Weeks)
	lastCol, err := ColumnName(totalCols)
	if err != nil {
		return err
	}
	labelStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: monthEndRedColor, Size: 9},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	if err != nil {
		return err
	}
	qtyStyle, err := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true, Color: monthEndRedColor, Size: 9},
		CustomNumFmt: strPtr("#,##0"),
	})
	if err != nil {
		return err
	}
	valueStyle, err := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true, Color: monthEndRedColor, Size: 9},
		CustomNumFmt: strPtr("$#,##0"),
	})
	if err != nil {
		return err
	}
	spacerWithBottomStyle, err := f.NewStyle(&excelize.Style{
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"D5CFC9"}},
		Border: []excelize.Border{
			{Type: "left", Color: "000000", Style: 1},
			{Type: "right", Color: "000000", Style: 1},
			{Type: "bottom", Color: "000000", Style: 1},
		},
	})
	if err != nil {
		return err
	}
	vBorders := []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
	}
	vBottomBorders := []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
		{Type: "bottom", Color: "000000", Style: 1},
	}
	indexDataStyle, err := f.NewStyle(&excelize.Style{
		Font:   &excelize.Font{Size: 8},
		Border: vBorders,
	})
	if err != nil {
		return err
	}
	intDataStyle, err := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Size: 8},
		CustomNumFmt: strPtr("#,##0"),
		Border:       vBorders,
	})
	if err != nil {
		return err
	}
	wosDataStyle, err := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Size: 8},
		CustomNumFmt: strPtr("#,##0.0"),
		Border:       vBorders,
	})
	if err != nil {
		return err
	}
	redLabelStyle, err := f.NewStyle(&excelize.Style{
		Font:   &excelize.Font{Color: monthEndRedColor, Size: 8},
		Border: vBorders,
	})
	if err != nil {
		return err
	}
	redQtyStyle, err := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Color: monthEndRedColor, Size: 8},
		CustomNumFmt: strPtr("#,##0"),
		Border:       vBorders,
	})
	if err != nil {
		return err
	}
	redValueStyle, err := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Color: monthEndRedColor, Size: 8},
		CustomNumFmt: strPtr("$#,##0"),
		Border:       vBorders,
	})
	if err != nil {
		return err
	}
	backOrderIndexStyle, err := f.NewStyle(&excelize.Style{
		Font:   &excelize.Font{Size: 8},
		Border: vBottomBorders,
	})
	if err != nil {
		return err
	}
	backOrderWeekStyle, err := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Size: 8},
		CustomNumFmt: strPtr("#,##0"),
		Border:       vBottomBorders,
	})
	if err != nil {
		return err
	}
	_ = spacerStyle
	_ = dataStyle

	// Total labels. The values themselves only exist under month-end columns.
	if err := f.SetCellStr("Month End", CellRef(MonthEndIndexCols, 1), "Total Month End INV"); err != nil {
		return err
	}
	if err := f.SetCellStr("Month End", CellRef(MonthEndIndexCols, 2), "Total Month End Value"); err != nil {
		return err
	}
	for _, c := range []int{MonthEndIndexCols} {
		for r := 1; r <= 2; r++ {
			if err := f.SetCellStyle("Month End", CellRef(c, r), CellRef(c, r), labelStyle); err != nil {
				return err
			}
		}
	}
	for _, j := range sheet.MonthEndCols {
		if j < 0 || j >= len(sheet.Weeks) {
			continue
		}
		col := MonthEndIndexCols + 1 + j
		if err := f.SetCellValue("Month End", CellRef(col, 1), sheet.TotalINV[j]); err != nil {
			return err
		}
		if err := f.SetCellStyle("Month End", CellRef(col, 1), CellRef(col, 1), qtyStyle); err != nil {
			return err
		}
		if err := f.SetCellValue("Month End", CellRef(col, 2), sheet.TotalValue[j]); err != nil {
			return err
		}
		if err := f.SetCellStyle("Month End", CellRef(col, 2), CellRef(col, 2), valueStyle); err != nil {
			return err
		}
	}

	// Header row 3: A..R plus the week codes.
	for i, name := range MonthEndHeaders {
		ref := CellRef(i+1, 3)
		if err := f.SetCellStr("Month End", ref, name); err != nil {
			return err
		}
		if err := f.SetCellStyle("Month End", ref, ref, headerStyle); err != nil {
			return err
		}
	}
	for i, w := range sheet.Weeks {
		col := MonthEndIndexCols + 1 + i
		ref := CellRef(col, 3)
		if n, err := strconv.Atoi(w.Code); err == nil {
			if err := f.SetCellInt("Month End", ref, int64(n)); err != nil {
				return err
			}
		} else if err := f.SetCellStr("Month End", ref, w.Code); err != nil {
			return err
		}
		if err := f.SetCellStyle("Month End", ref, ref, headerStyle); err != nil {
			return err
		}
	}

	// Date row 4: paint the full A..lastCol title band so A4..R4 shares the same
	// red background as the week dates, matching MPS/Local/Global row 2.
	if totalCols > 0 {
		if err := f.SetCellStyle("Month End", CellRef(1, 4), CellRef(totalCols, 4), dateStyle); err != nil {
			return err
		}
	}
	for i, w := range sheet.Weeks {
		col := MonthEndIndexCols + 1 + i
		ref := CellRef(col, 4)
		if err := f.SetCellValue("Month End", ref, w.Start); err != nil {
			return err
		}
		if err := f.SetCellStyle("Month End", ref, ref, dateStyle); err != nil {
			return err
		}
	}
	// Spacer row 5 only. Do not apply the date style across row 2: it would
	// overwrite the total cells' number format and Excel would read the values
	// as dates. Row 5 carries a bottom border so the first horizontal border sits
	// between row 5 and row 6 (the start of the first 14-row group).
	if totalCols > 0 {
		if err := f.SetCellStyle("Month End", CellRef(1, 5), CellRef(totalCols, 5), spacerWithBottomStyle); err != nil {
			return err
		}
	}

	resolver := newStyleResolver(f)
	styleCache := map[bundleStyleKey]int{}
	cfCache := map[string]int{}

	for r, row := range sheet.Rows {
		excelRow := MonthEndFirstDataRow + r
		field := strings.TrimSpace(row.Index[MonthEndIndexCols-1])
		for c := 0; c < MonthEndIndexCols; c++ {
			if row.Index[c] == "" {
				continue
			}
			if err := f.SetCellStr("Month End", CellRef(c+1, excelRow), row.Index[c]); err != nil {
				return err
			}
		}
		for i := 0; i < len(sheet.Weeks); i++ {
			if i >= len(row.Weeks) || row.Weeks[i] == nil {
				continue
			}
			if err := f.SetCellValue("Month End", CellRef(MonthEndIndexCols+1+i, excelRow), row.Weeks[i]); err != nil {
				return err
			}
		}

		// Base row styling by field rule:
		// - Every column has vertical left/right borders; horizontal borders only
		//   appear between 14-row groups (after row 5 and on BackOrder $ rows).
		// - Week cells use integer format "#,##0", except WOS ("#,##0.0"),
		//   Month End INV (red "#,##0"), Month End Value (red "$#,##0"),
		//   and BackOrder $ ("#,##0" with bottom border).
		idxStyle := indexDataStyle
		wkStyle := intDataStyle
		rColStyle := indexDataStyle
		switch {
		case strings.EqualFold(field, "WOS"):
			wkStyle = wosDataStyle
		case strings.EqualFold(field, "Month End INV"):
			rColStyle = redLabelStyle
			wkStyle = redQtyStyle
		case strings.EqualFold(field, "Month End Value"):
			rColStyle = redLabelStyle
			wkStyle = redValueStyle
		case strings.EqualFold(field, "BackOrder $"):
			idxStyle = backOrderIndexStyle
			rColStyle = backOrderIndexStyle
			wkStyle = backOrderWeekStyle
		}

		if err := f.SetCellStyle("Month End", CellRef(1, excelRow), CellRef(MonthEndIndexCols, excelRow), idxStyle); err != nil {
			return err
		}
		if rColStyle != idxStyle {
			if err := f.SetCellStyle("Month End", CellRef(MonthEndIndexCols, excelRow), CellRef(MonthEndIndexCols, excelRow), rColStyle); err != nil {
				return err
			}
		}
		if len(sheet.Weeks) > 0 {
			if err := f.SetCellStyle("Month End", CellRef(MonthEndIndexCols+1, excelRow), CellRef(totalCols, excelRow), wkStyle); err != nil {
				return err
			}
		}

		// Restore CalcOH / CalcOH2 cell colors (from source style fills or CFColors)
		// while preserving the integer number format and vertical-only borders.
		if monthEndRowKeepsWeekFill(row) {
			if sheet.StyleByID != nil && len(row.StyleIDs) > 0 {
				ids := make([]int, len(sheet.Weeks))
				for i := 0; i < len(sheet.Weeks); i++ {
					ids[i] = wkStyle
					colIdx := MonthEndIndexCols + i
					if colIdx >= len(row.StyleIDs) || row.StyleIDs[colIdx] == 0 {
						continue
					}
					dbID := row.StyleIDs[colIdx]
					key := bundleStyleKey{id: dbID, fill: true, numFmt: "#,##0"}
					if sid, ok := styleCache[key]; ok {
						ids[i] = sid
						continue
					}
					sig, ok := sheet.StyleByID(dbID)
					if !ok {
						continue
					}
					sig = monthEndWeekStyleWithFill(sig, "#,##0", vBorders)
					sid, _ := resolver.resolve(sig)
					styleCache[key] = sid
					ids[i] = sid
				}
				for _, run := range coalesceRuns(ids) {
					if err := f.SetCellStyle("Month End",
						CellRef(MonthEndIndexCols+run.from, excelRow),
						CellRef(MonthEndIndexCols+run.to, excelRow),
						run.styleID); err != nil {
						return err
					}
				}
			}

			for i, color := range row.CFColors {
				if i >= len(sheet.Weeks) {
					break
				}
				fill := bundleARGB(color)
				if fill == "" {
					continue
				}
				var st excelize.Style
				if sheet.StyleByID != nil {
					if c := MonthEndIndexCols + i; c < len(row.StyleIDs) && row.StyleIDs[c] != 0 {
						if sig, ok := sheet.StyleByID(row.StyleIDs[c]); ok {
							_ = json.Unmarshal(sig, &st)
						}
					}
				}
				if st.Font == nil {
					st.Font = &excelize.Font{Size: 8}
				}
				st.Fill = excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{fill}}
				st.Border = vBorders
				st.NumFmt = 0
				st.CustomNumFmt = strPtr("#,##0")
				payload, err := json.Marshal(st)
				if err != nil {
					continue
				}
				key := string(payload)
				sid, ok := cfCache[key]
				if !ok {
					sid, _ = resolver.resolve(payload)
					cfCache[key] = sid
				}
				ref := CellRef(MonthEndIndexCols+1+i, excelRow)
				if err := f.SetCellStyle("Month End", ref, ref, sid); err != nil {
					return err
				}
			}
		}

		// Notes travel with the row (shifted onto Month End's A..R + week layout).
		for col, c := range row.Comments {
			text := strings.TrimSpace(c.Text)
			if col < 1 || col > totalCols || text == "" {
				continue
			}
			author := c.Author
			if author == "" {
				author = "CLEAR"
			}
			if err := f.AddComment("Month End", excelize.Comment{
				Cell: CellRef(col, excelRow), Author: author, Text: text,
			}); err != nil {
				return err
			}
		}
	}

	lastRow := MonthEndFirstDataRow + len(sheet.Rows) - 1
	if lastRow < MonthEndFirstDataRow {
		lastRow = MonthEndFirstDataRow
	}
	if err := f.SetSheetDimension("Month End", fmt.Sprintf("A1:%s%d", lastCol, lastRow)); err != nil {
		return err
	}
	if err := f.SetColWidth("Month End", "A", lastCol, 13); err != nil {
		return err
	}
	if len(sheet.Rows) > 0 {
		if err := f.AutoFilter("Month End", fmt.Sprintf("A5:%s%d", lastCol, lastRow), nil); err != nil {
			return err
		}
	}
	return nil
}

func monthEndRowKeepsWeekFill(row MonthEndRow) bool {
	value := strings.TrimSpace(row.Index[MonthEndIndexCols-1])
	return strings.EqualFold(value, "CalcOH") || strings.EqualFold(value, "CalcOH2")
}

func monthEndWeekStyleWithFill(sig json.RawMessage, numFmt string, borders []excelize.Border) json.RawMessage {
	var st excelize.Style
	if err := json.Unmarshal(sig, &st); err != nil {
		return sig
	}
	st.Border = borders
	if numFmt != "" {
		st.NumFmt = 0
		st.CustomNumFmt = strPtr(numFmt)
	}
	b, err := json.Marshal(st)
	if err != nil {
		return sig
	}
	return b
}

func strPtr(s string) *string { return &s }
