// Package lc loads the Lending Club extract (Zenodo record 11295916, CC BY 4.0).
package lc

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Citation is the attribution CC BY 4.0 asks for; cmd/purpose prints it.
const Citation = "Ariza-Garzón, Sanz-Guerrero, Arroyo. Lending Club loan dataset for granting models. Zenodo 2024, doi:10.5281/zenodo.11295916, CC BY 4.0"

type Loan struct {
	ID      string
	IssueYr int
	Revenue float64
	DTI     float64
	Amount  float64
	FICO    float64
	EmpYrs  float64
	Home    string
	Purpose string
	Title   string
	Desc    string
	Default bool
}

// Text is what the borrower wrote, the only input a decision model gets for the purpose question.
func (l Loan) Text() string {
	return strings.TrimSpace(strings.TrimSpace(l.Title) + ". " + strings.TrimSpace(l.Desc))
}

var wanted = []string{"id", "issue_d", "revenue", "dti_n", "loan_amnt", "fico_n", "emp_length", "home_ownership_n", "purpose", "title", "desc", "Default"}

// Read streams the CSV and calls fn for each loan. A bad row is an error: nothing is skipped silently.
func Read(r io.Reader, fn func(Loan) error) error {
	cr := csv.NewReader(r)
	head, err := cr.Read()
	if err != nil {
		return err
	}
	col := map[string]int{}
	for i, h := range head {
		col[h] = i
	}
	for _, w := range wanted {
		if _, ok := col[w]; !ok {
			return fmt.Errorf("column %q not found; got %v", w, head)
		}
	}
	for line := 2; ; line++ {
		rec, err := cr.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("line %d: %w", line, err)
		}
		l, err := parse(rec, col)
		if err != nil {
			return fmt.Errorf("line %d: %w", line, err)
		}
		if err := fn(l); err != nil {
			return err
		}
	}
}

func parse(rec []string, col map[string]int) (Loan, error) {
	f := func(name string) (float64, error) {
		v, err := strconv.ParseFloat(rec[col[name]], 64)
		if err != nil {
			return 0, fmt.Errorf("%s=%q: %w", name, rec[col[name]], err)
		}
		return v, nil
	}
	var l Loan
	var err error
	issue := rec[col["issue_d"]]
	if len(issue) < 4 {
		return l, fmt.Errorf("issue_d=%q", issue)
	}
	if l.IssueYr, err = strconv.Atoi(issue[len(issue)-4:]); err != nil {
		return l, err
	}
	if l.Revenue, err = f("revenue"); err != nil {
		return l, err
	}
	if l.DTI, err = f("dti_n"); err != nil {
		return l, err
	}
	if l.Amount, err = f("loan_amnt"); err != nil {
		return l, err
	}
	if l.FICO, err = f("fico_n"); err != nil {
		return l, err
	}
	l.EmpYrs = empYears(rec[col["emp_length"]])
	l.ID, l.Home, l.Purpose = rec[col["id"]], rec[col["home_ownership_n"]], rec[col["purpose"]]
	l.Title, l.Desc = rec[col["title"]], rec[col["desc"]]
	l.Default = rec[col["Default"]] == "1"
	return l, nil
}

func empYears(s string) float64 {
	switch s {
	case "< 1 year":
		return 0
	case "10+ years":
		return 10
	}
	n, err := strconv.Atoi(strings.Fields(s + " ")[0])
	if err != nil {
		return 0
	}
	return float64(n)
}
