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

// WalletJSON is the public shape of a Wallet.
type WalletJSON struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	OpeningBalance int64     `json:"opening_balance"`
	Balance        int64     `json:"balance"`
	CreatedAt      time.Time `json:"created_at"`
}

func toWalletJSON(w db.GetWalletRow) WalletJSON {
	return WalletJSON{ID: w.ID.String(), Name: w.Name, OpeningBalance: w.OpeningBalance, Balance: w.Balance, CreatedAt: w.CreatedAt.Time}
}

type walletBody struct {
	Name           *string  `json:"name"`
	OpeningBalance *float64 `json:"opening_balance"`
}

// validate trims Name in place and returns Field errors. Create requires only
// name; PATCH validates only those present.
func (b *walletBody) validate(create bool) map[string]string {
	errs := map[string]string{}
	if b.Name == nil {
		if create {
			errs["name"] = "is required"
		}
	} else {
		n := strings.TrimSpace(*b.Name)
		b.Name = &n
		if l := utf8.RuneCountInString(n); l < 1 || l > 50 {
			errs["name"] = "must be 1 to 50 characters"
		}
	}
	if o := b.OpeningBalance; o != nil && (*o != math.Trunc(*o) || math.Abs(*o) > maxAmount) {
		errs["opening_balance"] = "must be a whole number from -999999999999 to 999999999999"
	}
	return errs
}

func walletNotFound(w http.ResponseWriter) {
	WriteError(w, http.StatusNotFound, CodeWalletNotFound, "wallet not found", nil)
}

// ListWallets serves GET /budget/wallets, unpaginated.
func (b Budget) ListWallets(w http.ResponseWriter, r *http.Request) {
	rows, err := b.Q.ListWallets(r.Context(), currentUser(r).Username)
	if err != nil {
		serverError(w, r, err)
		return
	}
	items := make([]WalletJSON, len(rows))
	for i, x := range rows {
		items[i] = toWalletJSON(db.GetWalletRow(x))
	}
	Write(w, http.StatusOK, items)
}

// CreateWallet serves POST /budget/wallets.
func (b Budget) CreateWallet(w http.ResponseWriter, r *http.Request) {
	var body walletBody
	if !decode(w, r, &body) {
		return
	}
	if errs := body.validate(true); len(errs) > 0 {
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid wallet", errs)
		return
	}
	var opening int64
	if body.OpeningBalance != nil {
		opening = int64(*body.OpeningBalance)
	}
	id, err := b.Q.CreateWallet(r.Context(), db.CreateWalletParams{
		Username: currentUser(r).Username, Name: *body.Name, OpeningBalance: opening,
	})
	b.respondWallet(w, r, http.StatusCreated, id, err)
}

// UpdateWallet serves PATCH /budget/wallets/{id}; omitted fields stay.
func (b Budget) UpdateWallet(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		walletNotFound(w)
		return
	}
	var body walletBody
	if !decode(w, r, &body) {
		return
	}
	if errs := body.validate(false); len(errs) > 0 {
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid wallet", errs)
		return
	}
	var opening pgtype.Int8
	if body.OpeningBalance != nil {
		opening = pgtype.Int8{Int64: int64(*body.OpeningBalance), Valid: true}
	}
	updated, err := b.Q.UpdateWallet(r.Context(), db.UpdateWalletParams{
		ID: id, Username: currentUser(r).Username, Name: text(body.Name), OpeningBalance: opening,
	})
	b.respondWallet(w, r, http.StatusOK, updated, err)
}

// respondWallet loads the Wallet with its balance and writes it, or the
// failure in err when the preceding write did not succeed.
func (b Budget) respondWallet(w http.ResponseWriter, r *http.Request, status int, id pgtype.UUID, err error) {
	if err == nil {
		var x db.GetWalletRow
		if x, err = b.Q.GetWallet(r.Context(), db.GetWalletParams{ID: id, Username: currentUser(r).Username}); err == nil {
			Write(w, status, toWalletJSON(x))
			return
		}
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		walletNotFound(w)
	case isNameTaken(err, "wallets_username_name_key"):
		WriteError(w, http.StatusConflict, CodeWalletNameTaken, "wallet name already used", nil)
	default:
		serverError(w, r, err)
	}
}

// DeleteWallet serves DELETE /budget/wallets/{id}.
func (b Budget) DeleteWallet(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		walletNotFound(w)
		return
	}
	n, err := b.Q.DeleteWallet(r.Context(), db.DeleteWalletParams{ID: id, Username: currentUser(r).Username})
	if isInUse(err) {
		WriteError(w, http.StatusConflict, CodeWalletInUse, "wallet has transactions", nil)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	if n == 0 {
		walletNotFound(w)
		return
	}
	WriteCode(w, http.StatusOK, CodeOK, "deleted")
}
