package handler

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Lev1reG/levireg-core/internal/db"
)

// SummaryLineJSON is one Category's total within a Monthly summary.
type SummaryLineJSON struct {
	Category TransactionCategoryJSON `json:"category"`
	Total    int64                   `json:"total"`
}

// DailyTotalJSON is one day's totals within a Monthly summary.
type DailyTotalJSON struct {
	Date         string `json:"date"`
	TotalIncome  int64  `json:"total_income"`
	TotalExpense int64  `json:"total_expense"`
	Net          int64  `json:"net"`
}

// WalletTotalJSON is one Wallet's totals within a Monthly summary.
type WalletTotalJSON struct {
	Wallet       TransactionWalletJSON `json:"wallet"`
	TotalIncome  int64                 `json:"total_income"`
	TotalExpense int64                 `json:"total_expense"`
	Net          int64                 `json:"net"`
}

// SummaryJSON is the public shape of a Monthly summary.
type SummaryJSON struct {
	Month        string            `json:"month"`
	TotalIncome  int64             `json:"total_income"`
	TotalExpense int64             `json:"total_expense"`
	Net          int64             `json:"net"`
	Income       []SummaryLineJSON `json:"income"`
	Expense      []SummaryLineJSON `json:"expense"`
	Daily        []DailyTotalJSON  `json:"daily"`
	Wallets      []WalletTotalJSON `json:"wallets"`
}

// MonthlySummary serves GET /budget/summary?month=YYYY-MM.
func (b Budget) MonthlySummary(w http.ResponseWriter, r *http.Request) {
	m := r.URL.Query().Get("month")
	month, err := time.Parse("2006-01", m)
	if err != nil {
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid query",
			map[string]string{"month": "is required as YYYY-MM"})
		return
	}
	user := currentUser(r).Username
	from := pgtype.Date{Time: month, Valid: true}
	to := pgtype.Date{Time: month.AddDate(0, 1, 0), Valid: true}
	rows, err := b.Q.MonthlySummary(r.Context(), db.MonthlySummaryParams{Username: user, FromDate: from, ToDate: to})
	if err != nil {
		serverError(w, r, err)
		return
	}
	days, err := b.Q.DailyTotals(r.Context(), db.DailyTotalsParams{Username: user, FromDate: from, ToDate: to})
	if err != nil {
		serverError(w, r, err)
		return
	}
	wallets, err := b.Q.WalletTotals(r.Context(), db.WalletTotalsParams{Username: user, FromDate: from, ToDate: to})
	if err != nil {
		serverError(w, r, err)
		return
	}
	s := SummaryJSON{
		Wallets: make([]WalletTotalJSON, len(wallets)),
		Month:   m, Income: []SummaryLineJSON{}, Expense: []SummaryLineJSON{},
		Daily: make([]DailyTotalJSON, len(days)),
	}
	for i, d := range days {
		s.Daily[i] = DailyTotalJSON{
			Date: d.Date.Time.Format(time.DateOnly), TotalIncome: d.TotalIncome,
			TotalExpense: d.TotalExpense, Net: d.TotalIncome - d.TotalExpense,
		}
	}
	for i, wt := range wallets {
		s.Wallets[i] = WalletTotalJSON{
			Wallet:      TransactionWalletJSON{ID: wt.WalletID.String(), Name: wt.WalletName},
			TotalIncome: wt.TotalIncome, TotalExpense: wt.TotalExpense, Net: wt.TotalIncome - wt.TotalExpense,
		}
	}
	for _, row := range rows {
		line := SummaryLineJSON{
			Category: TransactionCategoryJSON{ID: row.CategoryID.String(), Name: row.CategoryName, Direction: row.CategoryDirection},
			Total:    row.Total,
		}
		if row.CategoryDirection == "income" {
			s.Income = append(s.Income, line)
			s.TotalIncome += row.Total
		} else {
			s.Expense = append(s.Expense, line)
			s.TotalExpense += row.Total
		}
	}
	s.Net = s.TotalIncome - s.TotalExpense
	Write(w, http.StatusOK, s)
}
