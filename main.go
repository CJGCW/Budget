package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Transaction struct {
	Date       string
	Amount     float64
	Desc       string
	RawColumns []string // original row from file1 for exporting
}

// loadCSV auto-detects file format based on layout and normalizes.
func loadCSV(path string) ([]Transaction, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.LazyQuotes = true
	r.FieldsPerRecord = -1

	rows, err := r.ReadAll()
	if err != nil {
		return nil, nil, err
	}

	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("file empty")
	}

	for len(rows) > 0 {
		row := rows[0]

		// Remove empty/blank lines
		if len(row) == 0 || strings.TrimSpace(strings.Join(row, "")) == "" {
			fmt.Printf("Removing empty row %v\n", row)
			rows = rows[1:]
			continue
		}

		// Try to detect if this row is a header row
		isHeader := false
		for _, col := range row {
			c := strings.ToLower(strings.TrimSpace(col))
			if c == "date" || c == "amount" || c == "description" || c == "desc" {
				isHeader = true
				break
			}
		}

		if isHeader {
			// Stop stripping — this is the real header row
			break
		}

		// Otherwise remove the junk line and continue
		fmt.Printf("Removing non-header row %v\n", row)
		rows = rows[1:]
	}

	if len(rows) < 2 {
		return nil, nil, fmt.Errorf("file has no data rows")
	}

	header := rows[0]
	dataRows := rows[1:]
	transactions := []Transaction{}

	dateIdx, amountIdx, descIdx := -1, -1, -1

	for i, h := range header {
		name := strings.ToLower(strings.TrimSpace(h))

		switch {
		case name == "date":
			dateIdx = i
		case name == "amount":
			amountIdx = i
		case name == "description" || name == "desc":
			descIdx = i
		}
	}

	if dateIdx == -1 || amountIdx == -1 {
		fmt.Printf("row was %v", header)
		return nil, nil, fmt.Errorf("could not detect required columns: dateIdx=%d amountIdx=%d", dateIdx, amountIdx)
	}

	// Optional: some file types have no description column
	if descIdx == -1 {
		descIdx = -1 // code using it must check before accessing
	}

	for _, row := range dataRows {
		if len(row) == 0 {
			continue
		}

		// Pad missing columns
		for len(row) <= amountIdx {
			row = append(row, "")
		}

		dateStr := strings.TrimSpace(row[dateIdx])
		amtStr := strings.TrimSpace(row[amountIdx])
		desc := ""
		if len(row) > descIdx {
			desc = strings.TrimSpace(row[descIdx])
		}

		amtStr = strings.ReplaceAll(amtStr, "\"", "")
		amtStr = strings.ReplaceAll(amtStr, ",", "")

		if amtStr == "" {
			continue
		}

		amt, err := strconv.ParseFloat(amtStr, 64)
		if err != nil {
			continue
		}

		// Try several date formats
		formats := []string{"01/02/2006", "1/2/2006", "2006-01-02", "1/2/06"}
		var parsed time.Time
		for _, f := range formats {
			if t, err := time.Parse(f, dateStr); err == nil {
				parsed = t
				break
			}
		}

		if !parsed.IsZero() {
			dateStr = parsed.Format("2006-01-02")
		}

		transactions = append(transactions, Transaction{
			Date:       dateStr,
			Amount:     amt,
			Desc:       desc,
			RawColumns: row, // store original row for export
		})
	}

	return transactions, header, nil
}

// return a map key for matching
func key(t Transaction) string {
	return fmt.Sprintf("%s|%.2f", t.Date, t.Amount)
}

func main() {
	// Optional export flag
	export := flag.Bool("e", false, "Export missing rows from file1 to missing.csv")
	export2 := flag.Bool("export", false, "Export missing rows from file1 to missing.csv")
	flag.Parse()

	// Default filenames
	file1 := "account.csv"
	file2 := "report.csv"

	// Load file1
	list1, header1, err := loadCSV(file1)
	if err != nil {
		fmt.Println("Error loading file1:", err)
		return
	}

	// Load file2
	list2, _, err := loadCSV(file2)
	if err != nil {
		fmt.Println("Error loading file2:", err)
		return
	}

	// Maps for fast lookup
	set2 := map[string]bool{}
	for _, t := range list2 {
		set2[key(t)] = true
	}

	set1 := map[string]bool{}
	for _, t := range list1 {
		set1[key(t)] = true
	}

	// Compute diffs
	var missingIn2 []Transaction
	var missingIn1 []Transaction

	for _, t := range list1 {
		if !set2[key(t)] {
			missingIn2 = append(missingIn2, t)
		}
	}
	for _, t := range list2 {
		if !set1[key(t)] {
			missingIn1 = append(missingIn1, t)
		}
	}

	// If export selected → write missing rows from file1
	if *export || *export2 {
		out, err := os.Create("missing.csv")
		if err != nil {
			fmt.Println("Error creating missing.csv:", err)
			return
		}
		defer out.Close()

		w := csv.NewWriter(out)
		defer w.Flush()

		// Write header from file1
		w.Write(header1)

		// Write only rows missing from file1→file2
		for _, t := range missingIn2 {
			w.Write(t.RawColumns)
		}

		fmt.Println("Exported missing rows to missing.csv")
		return
	}

	// Otherwise normal behavior: print both lists
	fmt.Println("=== Missing in file 2 (present in file1 but not file2) ===")
	for _, t := range missingIn2 {
		fmt.Printf("%s | %.2f | %s\n", t.Date, t.Amount, t.Desc)
	}

	fmt.Println("\n=== Missing in file 1 (present in file2 but not file1) ===")
	for _, t := range missingIn1 {
		fmt.Printf("%s | %.2f | %s\n", t.Date, t.Amount, t.Desc)
	}
}
