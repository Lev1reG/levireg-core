package handler

import (
	"errors"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Lev1reG/levireg-core/internal/db"
)

const maxAmount = 999_999_999_999

// jakarta is fixed UTC+7 (no DST), which avoids depending on tzdata.
var jakarta = time.FixedZone("Asia/Jakarta", 7*3600)

// TransactionCategoryJSON is the Category embedded in a Transaction.
type TransactionCategoryJSON struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Direction string `json:"direction"`
}

// TransactionWalletJSON is the Wallet embedded in a Transaction.
type TransactionWalletJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TransactionJSON is the public shape of a Transaction.
type TransactionJSON struct {
	ID        string                  `json:"id"`
	Category  TransactionCategoryJSON `json:"category"`
	Wallet    TransactionWalletJSON   `json:"wallet"`
	Amount    int64                   `json:"amount"`
	Date      string                  `json:"date"`
	Note      *string                 `json:"note"`
	CreatedAt time.Time               `json:"created_at"`
}

func toTransactionJSON(t db.GetTransactionRow) TransactionJSON {
	j := TransactionJSON{
		ID:        t.ID.String(),
		Category:  TransactionCategoryJSON{ID: t.CategoryID.String(), Name: t.CategoryName, Direction: t.CategoryDirection},
		Wallet:    TransactionWalletJSON{ID: t.WalletID.String(), Name: t.WalletName},
		Amount:    t.Amount,
		Date:      t.TransactionDate.Time.Format(time.DateOnly),
		CreatedAt: t.CreatedAt.Time,
	}
	if t.Note.Valid {
		j.Note = &t.Note.String
	}
	return j
}

type transactionBody struct {
	CategoryID *string  `json:"category_id"`
	WalletID   *string  `json:"wallet_id"`
	Amount     *float64 `json:"amount"`
	Date       *string  `json:"date"`
	Note       *string  `json:"note"`
	// Parsed by validate.
	categoryID pgtype.UUID
	walletID   pgtype.UUID
	date       pgtype.Date
}

// validate checks the fields present (all of category_id, wallet_id and amount when
// create is true), trims Note and fills the parsed fields. A blank note is
// stored as NULL.
func (b *transactionBody) validate(create bool) map[string]string {
	errs := map[string]string{}
	switch {
	case b.CategoryID == nil:
		if create {
			errs["category_id"] = "is required"
		}
	case b.categoryID.Scan(*b.CategoryID) != nil:
		errs["category_id"] = "must be a valid id"
	}
	switch {
	case b.WalletID == nil:
		if create {
			errs["wallet_id"] = "is required"
		}
	case b.walletID.Scan(*b.WalletID) != nil:
		errs["wallet_id"] = "must be a valid id"
	}
	switch {
	case b.Amount == nil:
		if create {
			errs["amount"] = "is required"
		}
	case *b.Amount != math.Trunc(*b.Amount) || *b.Amount < 1 || *b.Amount > maxAmount:
		errs["amount"] = "must be a whole number from 1 to 999999999999"
	}
	if b.Date != nil {
		d, err := time.Parse(time.DateOnly, *b.Date)
		if err != nil {
			errs["date"] = "must be a date as YYYY-MM-DD"
		}
		b.date = pgtype.Date{Time: d, Valid: err == nil}
	}
	if b.Note != nil {
		n := strings.TrimSpace(*b.Note)
		b.Note = &n
		if utf8.RuneCountInString(n) > 255 {
			errs["note"] = "must be at most 255 characters"
		}
	}
	return errs
}

func (b *transactionBody) note() pgtype.Text {
	if b.Note == nil || *b.Note == "" {
		return pgtype.Text{}
	}
	return text(b.Note)
}

func transactionNotFound(w http.ResponseWriter) {
	WriteError(w, http.StatusNotFound, CodeTransactionNotFound, "transaction not found", nil)
}

// ownsCategory reports whether the signed-in User owns the Category; when not,
// it has already written the error response.
func (b Budget) ownsCategory(w http.ResponseWriter, r *http.Request, id pgtype.UUID) bool {
	_, err := b.Q.GetCategory(r.Context(), db.GetCategoryParams{ID: id, Username: currentUser(r).Username})
	return b.refExists(w, r, "category_id", "unknown category", err)
}

// ownsWallet is ownsCategory for the Wallet.
func (b Budget) ownsWallet(w http.ResponseWriter, r *http.Request, id pgtype.UUID) bool {
	_, err := b.Q.GetWallet(r.Context(), db.GetWalletParams{ID: id, Username: currentUser(r).Username})
	return b.refExists(w, r, "wallet_id", "unknown wallet", err)
}

func (b Budget) refExists(w http.ResponseWriter, r *http.Request, field, msg string, err error) bool {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid transaction",
			map[string]string{field: msg})
		return false
	case err != nil:
		serverError(w, r, err)
		return false
	}
	return true
}

// CreateTransaction serves POST /budget/transactions.
func (b Budget) CreateTransaction(w http.ResponseWriter, r *http.Request) {
	var body transactionBody
	if !decode(w, r, &body) {
		return
	}
	if errs := body.validate(true); len(errs) > 0 {
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid transaction", errs)
		return
	}
	if !b.ownsCategory(w, r, body.categoryID) || !b.ownsWallet(w, r, body.walletID) {
		return
	}
	if !body.date.Valid {
		today := time.Now().In(jakarta)
		body.date = pgtype.Date{Time: time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
	}
	created, err := b.Q.CreateTransaction(r.Context(), db.CreateTransactionParams{
		Username: currentUser(r).Username, CategoryID: body.categoryID, WalletID: body.walletID, Amount: int64(*body.Amount),
		TransactionDate: body.date, Note: body.note(),
	})
	b.respondTransaction(w, r, http.StatusCreated, created.ID, err)
}

// UpdateTransaction serves PATCH /budget/transactions/{id}; omitted fields stay.
func (b Budget) UpdateTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		transactionNotFound(w)
		return
	}
	var body transactionBody
	if !decode(w, r, &body) {
		return
	}
	if errs := body.validate(false); len(errs) > 0 {
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid transaction", errs)
		return
	}
	if body.CategoryID != nil && !b.ownsCategory(w, r, body.categoryID) {
		return
	}
	if body.WalletID != nil && !b.ownsWallet(w, r, body.walletID) {
		return
	}
	p := db.UpdateTransactionParams{
		ID: id, Username: currentUser(r).Username, CategoryID: body.categoryID, WalletID: body.walletID,
		SetNote: body.Note != nil, Note: body.note(), TransactionDate: body.date,
	}
	if body.Amount != nil {
		p.Amount = pgtype.Int8{Int64: int64(*body.Amount), Valid: true}
	}
	updated, err := b.Q.UpdateTransaction(r.Context(), p)
	b.respondTransaction(w, r, http.StatusOK, updated, err)
}

// respondTransaction loads the Transaction with its Category and writes it,
// or the failure in err when the preceding write did not succeed.
func (b Budget) respondTransaction(w http.ResponseWriter, r *http.Request, status int, id pgtype.UUID, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		transactionNotFound(w)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	t, err := b.Q.GetTransaction(r.Context(), db.GetTransactionParams{ID: id, Username: currentUser(r).Username})
	if err != nil {
		serverError(w, r, err)
		return
	}
	Write(w, status, toTransactionJSON(t))
}

// DeleteTransaction serves DELETE /budget/transactions/{id}.
func (b Budget) DeleteTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		transactionNotFound(w)
		return
	}
	n, err := b.Q.DeleteTransaction(r.Context(), db.DeleteTransactionParams{ID: id, Username: currentUser(r).Username})
	if err != nil {
		serverError(w, r, err)
		return
	}
	if n == 0 {
		transactionNotFound(w)
		return
	}
	WriteCode(w, http.StatusOK, CodeOK, "deleted")
}

// ListTransactions serves GET /budget/transactions with exactly one of
// month=YYYY-MM or date=YYYY-MM-DD.
func (b Budget) ListTransactions(w http.ResponseWriter, r *http.Request) {
	p, errs := ParsePagination(r)
	if errs == nil {
		errs = map[string]string{}
	}
	q := r.URL.Query()
	var from, to pgtype.Date
	switch {
	case q.Has("month") == q.Has("date"):
		errs["month"] = "exactly one of month (YYYY-MM) or date (YYYY-MM-DD) is required"
	case q.Has("month"):
		if month, err := time.Parse("2006-01", q.Get("month")); err != nil {
			errs["month"] = "is required as YYYY-MM"
		} else {
			from = pgtype.Date{Time: month, Valid: true}
			to = pgtype.Date{Time: month.AddDate(0, 1, 0), Valid: true}
		}
	default:
		if day, err := time.Parse(time.DateOnly, q.Get("date")); err != nil {
			errs["date"] = "must be a valid date as YYYY-MM-DD"
		} else {
			from = pgtype.Date{Time: day, Valid: true}
			to = pgtype.Date{Time: day.AddDate(0, 0, 1), Valid: true}
		}
	}
	var category pgtype.UUID
	if v := q.Get("category_id"); v != "" && category.Scan(v) != nil {
		errs["category_id"] = "must be a valid id"
	}
	var wallet pgtype.UUID
	if v := q.Get("wallet_id"); v != "" && wallet.Scan(v) != nil {
		errs["wallet_id"] = "must be a valid id"
	}
	if len(errs) > 0 {
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid query", errs)
		return
	}
	user := currentUser(r).Username
	total, err := b.Q.CountTransactions(r.Context(), db.CountTransactionsParams{
		Username: user, FromDate: from, ToDate: to, CategoryID: category, WalletID: wallet,
	})
	if err != nil {
		serverError(w, r, err)
		return
	}
	rows, err := b.Q.ListTransactions(r.Context(), db.ListTransactionsParams{
		Username: user, FromDate: from, ToDate: to, CategoryID: category, WalletID: wallet,
		PageLimit: int32(p.PerPage), PageOffset: int32(p.Offset()),
	})
	if err != nil {
		serverError(w, r, err)
		return
	}
	items := make([]TransactionJSON, len(rows))
	for i, t := range rows {
		items[i] = toTransactionJSON(db.GetTransactionRow(t))
	}
	WriteList(w, items, Meta{Page: p.Page, PerPage: p.PerPage, Total: int(total)})
}
