package eve

import (
	"encoding/json"
	"testing"
)

// The pilot's last days: two bounty payouts, 2,000,000 together; 10,000 Tritanium bought for 37,900
// with a 1,137 broker's fee; 5,000 of it sold for 21,500. In 2,021,500, out 39,037, net 1,982,463.
// ESI lists the journal in no order.
func pilotJournal() json.RawMessage {
	return json.RawMessage(`[
		{"id": 4, "amount": 21500, "balance": 11232463, "date": "2026-08-17T09:00:00Z", "description": "Market: Tritanium sold", "ref_type": "market_transaction"},
		{"id": 1, "amount": 1250000, "balance": 11250000, "date": "2026-08-15T10:00:00Z", "description": "Bounty prizes in Perimeter", "ref_type": "bounty_prizes"},
		{"id": 3, "amount": -1137, "balance": 11210963, "date": "2026-08-16T12:00:01Z", "ref_type": "brokers_fee"},
		{"id": 5, "amount": 750000, "balance": 11982463, "date": "2026-08-18T08:00:00Z", "description": "Bounty prizes in Jita", "reason": "587: 3", "ref_type": "bounty_prizes"},
		{"id": 2, "amount": -37900, "balance": 11212100, "date": "2026-08-16T12:00:00Z", "description": "Market: Tritanium bought", "ref_type": "market_transaction"}
	]`)
}

// The trades behind it, and 1,000 Pyerite sold at 18.50: bought 37,900, sold 21,500 + 18,500.
func pilotTrades() json.RawMessage {
	return json.RawMessage(`[
		{"transaction_id": 9002, "type_id": 34, "date": "2026-08-17T09:00:00Z", "is_buy": false, "location_id": 1030000000001, "quantity": 5000, "unit_price": 4.3},
		{"transaction_id": 9003, "type_id": 35, "date": "2026-08-17T15:00:00Z", "is_buy": false, "location_id": 60003760, "quantity": 1000, "unit_price": 18.5},
		{"transaction_id": 9001, "type_id": 34, "date": "2026-08-16T12:00:00Z", "is_buy": true, "location_id": 60003760, "quantity": 10000, "unit_price": 3.79}
	]`)
}

func walletHolder() *pilotESI {
	return &pilotESI{told: map[string]any{
		pilotGets("wallet", "journal"): pilotJournal(), pilotGets("wallet", "transactions"): pilotTrades(),
	}}
}

func TestTheWalletJournalTotalsIncomeAndSpendingAndRanksTheReasonsByISKMoved(t *testing.T) {
	t.Parallel()
	tools, ctx := walletHolder().signIn(t)
	got, err := tools.WalletHistory(ctx, WalletHistoryIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "period": "last ~30 days (ESI retention limit)",
		"total_income": "2.02m", "total_spending": "-39.04k", "net": "1.98m",
		"by_category": [
			{"ref_type": "bounty_prizes", "entries": 2, "income": "2.00m", "spending": "0.00", "net_isk": 2000000},
			{"ref_type": "market_transaction", "entries": 2, "income": "21.50k", "spending": "-37.90k", "net_isk": -16400},
			{"ref_type": "brokers_fee", "entries": 1, "income": "0.00", "spending": "-1.14k", "net_isk": -1137}
		],
		"journal": [
			{"date": "2026-08-18T08:00:00Z", "ref_type": "bounty_prizes", "amount": "750.00k", "description": "Bounty prizes in Jita"},
			{"date": "2026-08-17T09:00:00Z", "ref_type": "market_transaction", "amount": "21.50k", "description": "Market: Tritanium sold"},
			{"date": "2026-08-16T12:00:01Z", "ref_type": "brokers_fee", "amount": "-1.14k"},
			{"date": "2026-08-16T12:00:00Z", "ref_type": "market_transaction", "amount": "-37.90k", "description": "Market: Tritanium bought"},
			{"date": "2026-08-15T10:00:00Z", "ref_type": "bounty_prizes", "amount": "1.25m", "description": "Bounty prizes in Perimeter"}
		],
		"returned": 5, "total": 5, "truncated": false,
		"data_age": "0s old"
	}`)
}

func TestTheJournalKeptToOneReasonTotalsThatReasonAlone(t *testing.T) {
	t.Parallel()
	tools, ctx := walletHolder().signIn(t)
	got, err := tools.WalletHistory(ctx, WalletHistoryIn{RefType: bountyPrizes, ResponseFormat: formatDetailed, Limit: 1})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "period": "last ~30 days (ESI retention limit)",
		"total_income": "2.00m", "total_spending": "0.00", "net": "2.00m",
		"by_category": [{"ref_type": "bounty_prizes", "entries": 2, "income": "2.00m", "spending": "0.00", "net_isk": 2000000}],
		"journal": [{
			"date": "2026-08-18T08:00:00Z", "ref_type": "bounty_prizes", "amount": "750.00k", "amount_isk": 750000,
			"balance_after": "11.98m", "description": "Bounty prizes in Jita", "reason": "587: 3"
		}],
		"returned": 1, "total": 2, "truncated": true,
		"how_to_see_more": "Pass offset to continue, or narrow with `+"`ref_type`"+`.",
		"data_age": "0s old"
	}`)
}

func TestAReasonTheJournalDoesNotHoldListsTheOnesItDoes(t *testing.T) {
	t.Parallel()
	tools, ctx := walletHolder().signIn(t)
	got, err := tools.WalletHistory(ctx, WalletHistoryIn{RefType: "insurance"})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "period": "last ~30 days (ESI retention limit)",
		"journal": [], "ref_types_present": ["bounty_prizes", "brokers_fee", "market_transaction"]
	}`)
}

func TestMarketTradesAreListedNewestFirstWithWhatWasBoughtAndSold(t *testing.T) {
	t.Parallel()
	tools, ctx := walletHolder().signIn(t)
	got, err := tools.WalletHistory(ctx, WalletHistoryIn{Kind: fTransactions})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "period": "last ~30 days (ESI retention limit)",
		"total_bought": "37.90k", "total_sold": "40.00k", "gross_margin": "2.10k",
		"covers": "2026-08-16T12:00:00Z to 2026-08-17T15:00:00Z (3 trades)",
		"margin_caveat": "Sold minus bought over the trades in `+"`covers`"+`, not per-item profit.",
		"transactions": [
			{"date": "2026-08-17T15:00:00Z", "side": "sell", "item": "Pyerite", "quantity": 1000, "total": "18.50k"},
			{"date": "2026-08-17T09:00:00Z", "side": "sell", "item": "Tritanium", "quantity": 5000, "total": "21.50k"},
			{"date": "2026-08-16T12:00:00Z", "side": "buy", "item": "Tritanium", "quantity": 10000, "total": "37.90k"}
		],
		"returned": 3, "total": 3, "truncated": false,
		"data_age": "0s old"
	}`)
}

func TestJournalAndTradesAskedTogetherComeInASectionEach(t *testing.T) {
	t.Parallel()
	tools, ctx := walletHolder().signIn(t)
	got, err := tools.WalletHistory(ctx, WalletHistoryIn{Kind: vBoth, ResponseFormat: formatDetailed, Limit: 1, Offset: 1})
	answer := answered(t, got, err)
	journal, trades := asMap(t, answer["journal_section"]), asMap(t, answer["transactions_section"])
	wantJSON(t, map[string]any{fJournal: journal[fJournal], fTransactions: trades[fTransactions]}, `{
		"journal": [{
			"date": "2026-08-17T09:00:00Z", "ref_type": "market_transaction", "amount": "21.50k", "amount_isk": 21500,
			"balance_after": "11.23m", "description": "Market: Tritanium sold"
		}],
		"transactions": [{
			"date": "2026-08-17T09:00:00Z", "side": "sell", "item": "Tritanium", "quantity": 5000, "total": "21.50k",
			"unit_price": "4.30", "location": "Jita - Fixture Citadel"
		}]
	}`)
	if journal["net"] != "1.98m" || trades["gross_margin"] != "2.10k" || answer[fCharacter] != fixturePilotName {
		t.Fatalf("each section keeps the totals of its whole window: %+v", answer)
	}
}

func TestAWalletWithoutTradesSaysSo(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets("wallet", "transactions"): []any{}}}).signIn(t)
	got, err := tools.WalletHistory(ctx, WalletHistoryIn{Kind: fTransactions})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "period": "last ~30 days (ESI retention limit)",
		"transactions": [], "note": "No market trades in the retained window.", "data_age": "0s old"
	}`)
}
