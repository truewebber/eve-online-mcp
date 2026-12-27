package eve

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/j"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// PLEX trades in a region of its own: no other region has orders or history for it.
	plexTypeID     = 44992
	plexRegionID   = 19000001
	plexMarketName = "the global PLEX market"
)

type marketPriceIn struct {
	Item         string `json:"item"                     jsonschema:"Exact item type name, e.g. 'Tritanium' or 'Rifter'. Must match the in-game name exactly."`
	Hub          string `json:"hub,omitempty"            jsonschema:"Trade hub to price at: 'jita', 'amarr', 'dodixie', 'rens' or 'hek'. Empty means the hub of the given region, or Jita when no region is given."`
	Region       string `json:"region,omitempty"         jsonschema:"Exact region name. A region with one of the five trade hubs is priced at that hub; any other region is priced whole."`
	WholeRegion  *bool  `json:"whole_region,omitempty"   jsonschema:"Price across every station in the region instead of just the main hub."`
	Quantity     *int   `json:"quantity,omitempty"       jsonschema:"Units to buy or sell right now. Adds buy_now and sell_now: what that many units cost or bring when the orders are taken one by one, best price first."`
	PriceBandPct *int   `json:"price_band_pct,omitempty" jsonschema:"How far from the best price an order may be and still count, in percent. Default 10. Raise it when beyond_band shows orders you would take."`
	HistoryDays  int    `json:"history_days,omitempty"   jsonschema:"Summarise this many days of daily price history. 0 skips it."`
}

type marketOrdersIn struct {
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type marketContractsIn struct {
	OutstandingOnly *bool  `json:"outstanding_only,omitempty" jsonschema:"Only contracts still awaiting action. Default true."`
	Page            int    `json:"page,omitempty"             jsonschema:"Which page of results to fetch, starting at 1. The result says which page it is and how many exist. Only reach for page 2 if the user asked for more than page 1 showed."`
	Limit           int    `json:"limit,omitempty"            jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	ResponseFormat  string `json:"response_format,omitempty"  jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

func registerMarket(s *mcp.Server) {
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_market_price",
		Title:       "Market price",
		Description: "Live best buy and sell price for an item, from real orders on the market.\n\nUse this — not the average price in asset or mining results — whenever the answer involves actually buying or selling something. best_sell is what you would pay to buy right now; best_buy is what you would get selling instantly.\n\nThe quote is for one trade hub station: Jita 4-4 unless hub or region says otherwise. priced_at names the place that was priced. Sell orders count when they are at that station. Buy orders count when they reach it: placed there, or placed elsewhere with a range that covers it. A side with no such orders is empty, never filled from elsewhere.\n\nA book has a tail nobody trades against: bids of 0.01 ISK, asks at a thousand times the price. Only orders within price_band_pct of the best price of their side are counted, in the volumes and in the walk; beyond_band says how many units lie outside and at what price they start.\n\nThe best price may cover only a few units. Pass quantity to learn what a real amount costs: buy_now walks the sell orders, sell_now walks the buy orders. What the band does not cover is the shortfall. Fees are not included.\n\nPLEX trades on one market for all regions: hub, region and whole_region do not apply to it.\n\nReturns: priced_at, best_sell, best_buy, spread_pct, volumes, price_band_pct, beyond_band, ccp_average_price, packaged_volume_m3; with quantity also buy_now and sell_now.",
	}), sessionTool(eveMarketPrice))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_market_orders",
		Title:       "Market orders",
		Description: "The character's own open buy and sell orders, with fill progress and expiry.\n\nReturns: open_orders, sell_side_value, buy_escrow_locked, orders[].",
	}), sessionTool(eveMarketOrders))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_market_contracts",
		Title:       "Contracts",
		Description: "Contracts the character issued or was assigned, newest first within the page.\n\nCourier contracts are the ones with a collateral and a reward. Returns: total, outstanding, contracts[], page, total_pages.",
	}), sessionTool(eveMarketContracts))
}

func eveMarketPrice(ctx context.Context, a *session.Session, in marketPriceIn) (any, error) {
	if strings.TrimSpace(in.Item) == "" {
		return nil, ValidationError{Field: "item", Invariant: invariantRequired}
	}
	if in.Quantity != nil && *in.Quantity < 1 {
		return nil, ValidationError{Field: fQuantity, Invariant: "must be at least 1"}
	}
	bandPct, err := priceBandOf(in)
	if err != nil {
		return nil, err
	}
	match, err := resolveNamed(ctx, a, in.Item, []string{catInventoryTypes})
	if err != nil {
		return nil, err
	}
	if match.Chosen == nil {
		return nil, UnresolvedError{Names: []string{in.Item}}
	}
	place, err := marketPlace(ctx, a, in, match.Chosen.ID)
	if err != nil {
		return nil, err
	}
	if len(place.names) > 0 {
		return nil, UnresolvedError{Names: place.names}
	}
	book, err := a.Resolver.OrderBook(ctx, match.Chosen.ID, place.regionID)
	if err != nil {
		return nil, wrap("eveMarketPrice", err)
	}
	counted, err := countedOrders(ctx, a, book.Orders, place.hub)
	if err != nil {
		return nil, err
	}
	out, err := marketQuoteView(ctx, a, quoteView{
		match: match, book: book, counted: counted, place: place, item: in.Item, quantity: in.Quantity,
		bandPct: bandPct, sells: cutAtBand(counted.sells, bandPct), buys: cutAtBand(counted.buys, bandPct),
	})
	if err != nil {
		return nil, err
	}
	if in.HistoryDays > 0 {
		h, histErr := marketHistory(ctx, a, match.Chosen.ID, place.regionID, in.HistoryDays)
		if histErr == nil {
			out["history"] = h
		}
	}

	return out, nil
}

// priceBandOf is the band a call asks for: price_band_pct, or the default when it is not given.
func priceBandOf(in marketPriceIn) (int, error) {
	if in.PriceBandPct == nil {
		return defaultPriceBandPct, nil
	}
	if *in.PriceBandPct < 0 || *in.PriceBandPct > maxPriceBandPct {
		return 0, ValidationError{Field: fPriceBandPct, Invariant: "must be between 0 and 100"}
	}

	return *in.PriceBandPct, nil
}

func resolveNamed(ctx context.Context, a *session.Session, name string, only []string) (esi.NameResolution, error) {
	resolved, err := a.Resolver.ResolveNames(ctx, []string{name}, nil, only)
	if err != nil {
		return esi.NameResolution{}, wrap("resolveNamed", err)
	}

	return resolved[strings.ToLower(strings.TrimSpace(name))], nil
}

type marketPlaceResult struct {
	regionID   int
	regionName string
	// hub is nil when the whole region or the PLEX market is priced.
	hub          *tradeHub
	stationName  string
	names        []string
	global       bool
	placeIgnored bool
	// The asked region has none of the five hubs, so all of it is priced.
	noHub bool
}

func (p marketPlaceResult) pricedAt() string {
	switch {
	case p.global:
		return plexMarketName
	case p.hub != nil:
		return p.stationName
	default:
		return "all of " + p.regionName
	}
}

func marketPlace(ctx context.Context, a *session.Session, in marketPriceIn, typeID int) (marketPlaceResult, error) {
	if typeID == plexTypeID {
		asked := strings.TrimSpace(in.Region) != "" || in.WholeRegion != nil || strings.TrimSpace(in.Hub) != ""

		return marketPlaceResult{regionID: plexRegionID, global: true, placeIgnored: asked}, nil
	}
	key, err := pickEnum(fHub, in.Hub, "", hubKeys()...)
	if err != nil {
		return marketPlaceResult{}, err
	}
	hub, given := hubByKey(key)
	picked, err := pricedRegion(ctx, a, in.Region, askedHub{hub: hub, given: given})
	out, priced := picked.place, picked.hub
	if err != nil || out.names != nil || boolDef(in.WholeRegion, false) {
		return out, err
	}
	if priced == nil {
		out.noHub = true

		return out, nil
	}
	out.hub = priced
	if out.stationName, err = a.Resolver.Name(ctx, priced.StationID, nil); err != nil {
		return marketPlaceResult{}, wrap("marketPlace", err)
	}

	return out, nil
}

type askedHub struct {
	hub   tradeHub
	given bool
}

// pricedPlace is the region to read and the hub to price in it. A nil hub means the asked region has none.
type pricedPlace struct {
	place marketPlaceResult
	hub   *tradeHub
}

// pricedRegion picks the hub asked, else the region's own, else Jita when no region is asked either.
func pricedRegion(ctx context.Context, a *session.Session, region string, asked askedHub) (pricedPlace, error) {
	if strings.TrimSpace(region) == "" {
		hub := asked.hub
		if !asked.given {
			hub, _ = hubByKey(hubJita)
		}
		name, err := a.Resolver.Name(ctx, hub.RegionID, nil)
		if err != nil {
			return pricedPlace{}, wrap("pricedRegion", err)
		}

		return pricedPlace{place: marketPlaceResult{regionID: hub.RegionID, regionName: name}, hub: &hub}, nil
	}
	r, err := resolveNamed(ctx, a, region, []string{"regions"})
	if err != nil {
		return pricedPlace{}, err
	}
	if r.Chosen == nil {
		return pricedPlace{place: marketPlaceResult{names: []string{region}}, hub: nil}, nil
	}
	out := marketPlaceResult{regionID: r.Chosen.ID, regionName: r.Chosen.Name}
	if asked.given {
		if asked.hub.RegionID != out.regionID {
			return pricedPlace{}, ValidationError{Field: fHub, Invariant: fmt.Sprintf("contradicts region: %s is not in %s; give one of the two", asked.hub.ShortName, out.regionName)}
		}

		return pricedPlace{place: out, hub: &asked.hub}, nil
	}
	if own, has := hubOfRegion(out.regionID); has {
		return pricedPlace{place: out, hub: &own}, nil
	}

	return pricedPlace{place: out, hub: nil}, nil
}

type quoteView struct {
	match    esi.NameResolution
	book     esi.OrderBook
	counted  countedBook
	place    marketPlaceResult
	item     string
	quantity *int
	bandPct  int
	// The counted orders of each side, cut at bandPct.
	sells, buys bookSide
}

func marketQuoteView(ctx context.Context, a *session.Session, in quoteView) (map[string]any, error) {
	typeID := in.match.Chosen.ID
	average := a.Resolver.ReferencePrice(ctx, typeID)
	info, err := a.Resolver.TypeInfo(ctx, typeID)
	if err != nil {
		return nil, wrap("marketQuoteView", err)
	}
	vol := info["packaged_volume"]
	if vol == nil {
		vol = info["volume"]
	}
	bestSell, bestBuy := bestPrice(in.counted.sells), bestPrice(in.counted.buys)
	out := compact(map[string]any{
		fItem: in.match.Chosen.Name, "priced_at": in.place.pricedAt(),
		"best_sell": isk(bestSell), "best_sell_isk": bestSell,
		"best_buy": isk(bestBuy), "best_buy_isk": bestBuy,
		"spread_pct": marketSpread(bestSell, bestBuy), "sell_volume_available": volumeOf(in.sells.inBand),
		"buy_volume_wanted": volumeOf(in.buys.inBand), fPriceBandPct: in.bandPct,
		"beyond_band": beyondBandView(in.sells, in.buys), "ccp_average_price": isk(average),
		"packaged_volume_m3": vol, fDataAge: in.book.DataAge,
	})
	var depth *marketDepth
	if in.quantity != nil {
		depth = &marketDepth{
			quantity: *in.quantity,
			buyNow:   walkOrders(in.sells.inBand, *in.quantity),
			sellNow:  walkOrders(in.buys.inBand, *in.quantity),
		}
		withStations := in.place.hub == nil && !in.place.global
		out["buy_now"] = depthSideView(depth.buyNow, depth.quantity, withStations)
		out["sell_now"] = depthSideView(depth.sellNow, depth.quantity, withStations)
	}
	if note := marketNote(in, depth); note != "" {
		out[fNote] = note
	}
	if in.match.Ambiguous() {
		others := make([]string, 0, len(in.match.Alternatives))
		for _, m := range in.match.Alternatives {
			others = append(others, fmt.Sprintf("#%d", m.ID))
		}
		out["ambiguity_note"] = fmt.Sprintf("%d item types are named %q; priced #%d. Others: %s. Call eve_universe_search with categories='inventory_type' to pick.", len(in.match.Alternatives)+1, in.item, typeID, strings.Join(others, ", "))
	}

	return out, nil
}

// marketNote says what the numbers alone do not: a side with no orders, a quantity the orders
// cannot fill, and orders that were not looked at. With no quantity asked, depth is nil.
func marketNote(in quoteView, depth *marketDepth) string {
	var parts []string
	if in.place.global {
		parts = append(parts, "PLEX trades on one market for all regions.")
		if in.place.placeIgnored {
			parts = append(parts, "hub, region and whole_region are ignored for PLEX.")
		}
	}
	if in.place.noHub {
		parts = append(parts, in.place.regionName+" has no known trade hub, so the whole region is priced.")
	}
	gap, thin := marketGapNote(in), thinBookNote(in, depth)
	parts = append(parts, gap, thin)
	if in.place.hub != nil && gap+thin != "" {
		parts = append(parts, "Try whole_region=true to price across all of "+in.place.regionName+".")
	}
	if in.counted.unmeasured > 0 {
		parts = append(parts, fmt.Sprintf("%d buy orders were left out: one call measures the way to the hub from at most %d systems.", in.counted.unmeasured, maxMeasuredSystems))
	}
	if in.book.Incomplete {
		parts = append(parts, "ESI has more pages of orders than were read, so the quote may be incomplete.")
	}

	return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), " ")
}

// marketGapNote says which side has no orders. Across a region it speaks only when both are missing.
func marketGapNote(in quoteView) string {
	noSell, noBuy := len(in.counted.sells) == 0, len(in.counted.buys) == 0
	switch {
	case in.place.global:
		return ""
	case in.place.hub == nil && noSell && noBuy:
		return "No orders in " + in.place.regionName + ". Try a different region — not everything is traded outside the main hubs."
	case in.place.hub == nil:
		return ""
	case noSell && noBuy:
		return "No sell orders at " + in.place.stationName + " and no buy orders reach it."
	case noSell:
		return "No sell orders at " + in.place.stationName + "."
	case noBuy:
		return "No buy orders reach " + in.place.stationName + "."
	default:
		return ""
	}
}

func marketSpread(bestSell, bestBuy any) any {
	if bestSell == nil || bestBuy == nil {
		return nil
	}
	bs, bb := j.Float(bestSell), j.Float(bestBuy)
	if bs == 0 {
		return nil
	}

	return mathRound(percentScale*(bs-bb)/bs, decimalPlaces)
}

func eveMarketOrders(ctx context.Context, a *session.Session, in marketOrdersIn) (any, error) {
	if err := rejectUnknownFormat(in.ResponseFormat); err != nil {
		return nil, err
	}
	token, err := a.Character(ctx)
	if err != nil {
		return nil, wrap("eveMarketOrders", err)
	}
	if err := a.RequireScope(token, "esi-markets.read_character_orders.v1", "market orders"); err != nil {
		return nil, wrap("eveMarketOrders", err)
	}
	cid := token.CharacterID
	result, err := a.ESI.Get(ctx, esiPath("characters", esiID(cid), "orders"), &cid, nil, nil)
	if err != nil {
		return nil, wrap("eveMarketOrders", err)
	}

	return formatOrders(ctx, a, orderView{
		character: token.CharacterName, cid: cid, data: result.Data, stale: result.StaleNote(),
		limit: limitOr(in.Limit, limitLong), conciseMode: concise(in.ResponseFormat),
	})
}

func eveMarketContracts(ctx context.Context, a *session.Session, in marketContractsIn) (any, error) {
	if err := rejectUnknownFormat(in.ResponseFormat); err != nil {
		return nil, err
	}
	token, err := a.Character(ctx)
	if err != nil {
		return nil, wrap("eveMarketContracts", err)
	}
	if err := a.RequireScope(token, "esi-contracts.read_character_contracts.v1", fContracts); err != nil {
		return nil, wrap("eveMarketContracts", err)
	}
	cid := token.CharacterID
	result, err := a.ESI.Get(ctx, esiPath("characters", esiID(cid), "contracts"), &cid, esiPageQuery(in.Page, nil), nil)
	if err != nil {
		return nil, wrap("eveMarketContracts", err)
	}

	return formatContracts(ctx, a, contractView{
		character: token.CharacterName, cid: cid, data: result.Data, stale: result.StaleNote(),
		outstandingOnly: boolDef(in.OutstandingOnly, true), page: in.Page, totalPages: result.PageCount(),
		limit: limitOr(in.Limit, limitDefault), conciseMode: concise(in.ResponseFormat),
	})
}

func marketHistory(ctx context.Context, a *session.Session, typeID, regionID, days int) (map[string]any, error) {
	result, err := a.ESI.Get(ctx, esiPath("markets", esiID(regionID), "history"), nil, map[string]any{fTypeID: typeID}, nil)
	if err != nil {
		return nil, wrap("marketHistory", err)
	}
	history := j.Maps(result.Data)
	if days > len(history) {
		days = len(history)
	}
	recent := history[len(history)-days:]
	if len(recent) == 0 {
		return map[string]any{fNote: "No trade history for this item in this region."}, nil
	}
	var avg, volume, first float64
	low, high := j.Float(recent[0]["lowest"]), j.Float(recent[0]["highest"])
	for i, h := range recent {
		avg += j.Float(h["average"])
		volume += j.Float(h["volume"])
		if i == 0 {
			first = j.Float(h["average"])
		}
		if j.Float(h["lowest"]) < low {
			low = j.Float(h["lowest"])
		}
		if j.Float(h["highest"]) > high {
			high = j.Float(h["highest"])
		}
	}
	avg /= float64(len(recent))
	var trend any
	if first != 0 {
		trend = mathRound(percentScale*(j.Float(recent[len(recent)-1]["average"])-first)/first, decimalPlaces)
	}

	return map[string]any{
		"days": len(recent), "average_price": isk(avg), "daily_volume": int(volume / float64(len(recent))),
		"period_low": isk(low), "period_high": isk(high), "trend_pct": trend,
	}, nil
}

type orderView struct {
	character   string
	cid         int
	data        any
	stale       string
	limit       int
	conciseMode bool
	walletNames map[int]string
}

func formatOrders(ctx context.Context, a *session.Session, in orderView) (map[string]any, error) {
	orders := j.Maps(in.data)
	if len(orders) == 0 {
		return map[string]any{fCharacter: in.character, fOrders: []any{}, fNote: "No open market orders.", fDataAge: in.stale}, nil
	}
	typeSet, placeSet := map[int]struct{}{}, map[int]struct{}{}
	for _, o := range orders {
		typeSet[j.Int(o[fTypeID])] = struct{}{}
		placeSet[j.Int(o["location_id"])] = struct{}{}
	}
	names, err := a.Resolver.Names(ctx, setToList(typeSet), nil)
	if err != nil {
		return nil, wrap("formatOrders", err)
	}
	places, err := a.Resolver.Names(ctx, setToList(placeSet), &in.cid)
	if err != nil {
		return nil, wrap("formatOrders", err)
	}
	now := time.Now().UTC()
	var rows []map[string]any
	var sellValue, buyEscrow float64
	for _, o := range orders {
		isBuy := j.Bool(o["is_buy_order"])
		remaining := j.Int(o["volume_remain"])
		if isBuy {
			buyEscrow += j.Float(o["escrow"])
		} else {
			sellValue += j.Float(o[fPrice]) * float64(remaining)
		}
		issued := parseTime(j.Str(o["issued"]))
		expiresIn := vUnknown
		if issued != nil {
			expires := issued.Add(time.Duration(j.Int(o["duration"])) * 24 * time.Hour)
			expiresIn = humanDelta(expires.Sub(now))
		}
		var filled any
		if tot := j.Float(o["volume_total"]); tot != 0 {
			filled = mathRound(percentScale*(1-float64(remaining)/tot), 1)
		}
		side := "sell"
		if isBuy {
			side = "buy"
		}
		row := map[string]any{
			fSide: side, fItem: names[j.Int(o[fTypeID])], fPrice: isk(o[fPrice]),
			"remaining": remaining, "filled_pct": filled,
			fLocation: nameOr(places, j.Int(o["location_id"])), "expires_in": expiresIn,
		}
		if isBuy {
			row["range"] = o["range"]
			row["escrow"] = isk(o["escrow"])
		}
		if in.walletNames != nil {
			row[fWallet] = walletLabel(j.Int(o["wallet_division"]), in.walletNames)
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, k int) bool {
		if j.Str(rows[i][fSide]) != j.Str(rows[k][fSide]) {
			return j.Str(rows[i][fSide]) < j.Str(rows[k][fSide])
		}

		return j.Str(rows[i][fItem]) < j.Str(rows[k][fItem])
	})
	paged := applyLimit(rows, in.limit, "")
	keep := []string{fSide, fItem, fPrice, "remaining", "filled_pct", fLocation, "expires_in"}
	if in.walletNames != nil {
		keep = append(keep, fWallet)
	}

	return merge(map[string]any{
		fCharacter: in.character, "open_orders": len(rows),
		"sell_side_value": isk(sellValue), "buy_escrow_locked": isk(buyEscrow),
		fDataAge: in.stale, fOrders: project(paged.Rows, keep, in.conciseMode),
	}, paged.fields), nil
}

type contractView struct {
	character               string
	cid                     int
	data                    any
	stale                   string
	outstandingOnly         bool
	page, totalPages, limit int
	conciseMode, corp       bool
}

func formatContracts(ctx context.Context, a *session.Session, in contractView) (map[string]any, error) {
	contracts := j.Maps(in.data)
	if in.outstandingOnly {
		contracts = outstandingContracts(contracts)
	}
	if len(contracts) == 0 {
		return merge(map[string]any{fCharacter: in.character, fContracts: []any{}, fNote: contractEmptyNote(in), fDataAge: in.stale}, pageByNumber(nil, in.page, in.totalPages, in.limit).fields), nil
	}
	idSet := map[int]struct{}{}
	for _, c := range contracts {
		for _, k := range []string{"issuer_id", "assignee_id", "issuer_corporation_id", "acceptor_id", "start_location_id", "end_location_id"} {
			if j.Int(c[k]) != 0 {
				idSet[j.Int(c[k])] = struct{}{}
			}
		}
	}
	names, err := a.Resolver.Names(ctx, setToList(idSet), &in.cid)
	if err != nil {
		return nil, wrap("formatContracts", err)
	}
	sort.Slice(contracts, func(i, k int) bool { return j.Str(contracts[i]["date_issued"]) > j.Str(contracts[k]["date_issued"]) })
	listed := contractRows(contracts, names, in.corp)
	paged := pageByNumber(listed.rows, in.page, in.totalPages, in.limit)
	keep := []string{fType, fStatus, fTitle, fPrice, fReward, fCollateral, fFrom, "to", fExpires}
	if in.corp {
		keep = []string{fType, fStatus, fTitle, "issuer", fPrice, fReward, fCollateral, fFrom, "to", fExpires}
	}

	return merge(map[string]any{
		fCharacter: in.character, fTotal: len(listed.rows), vOutstanding: listed.outstanding,
		fDataAge: in.stale, fContracts: project(paged.Rows, keep, in.conciseMode),
	}, paged.fields), nil
}

func outstandingContracts(contracts []map[string]any) []map[string]any {
	var filtered []map[string]any
	for _, c := range contracts {
		if j.Str(c[fStatus]) == vOutstanding {
			filtered = append(filtered, c)
		}
	}

	return filtered
}

func contractEmptyNote(in contractView) string {
	if in.corp && in.outstandingOnly {
		return "No outstanding corporation contracts. Pass outstanding_only=false to include finished and expired ones."
	}
	if in.outstandingOnly {
		return "No outstanding contracts. Pass outstanding_only=false to include finished and expired ones."
	}

	return "This character has no contracts at all, in any state."
}

type contractList struct {
	rows        []map[string]any
	outstanding int
}

func contractRows(contracts []map[string]any, names map[int]string, corp bool) contractList {
	var out contractList
	for _, c := range contracts {
		if j.Str(c[fStatus]) == vOutstanding {
			out.outstanding++
		}
		issuer := names[j.Int(c["issuer_id"])]
		if issuer == "" {
			issuer = names[j.Int(c["issuer_corporation_id"])]
		}
		row := map[string]any{
			fType: c[fType], fStatus: c[fStatus], fTitle: c[fTitle], "issuer": issuer,
			fPrice: nilIfZero(c[fPrice]), fReward: nilIfZero(c[fReward]), fCollateral: nilIfZero(c[fCollateral]),
			fFrom: names[j.Int(c["start_location_id"])], "to": names[j.Int(c["end_location_id"])],
			fExpires: c["date_expired"], "volume_m3": c["volume"], "issued": c["date_issued"],
			"contract_id": c["contract_id"],
		}
		if corp {
			row["assignee"] = names[j.Int(c["assignee_id"])]
		}
		out.rows = append(out.rows, row)
	}

	return out
}

func nilIfZero(v any) any {
	if j.Float(v) == 0 {
		return nil
	}

	return isk(v)
}

func walletLabel(division int, names map[int]string) string {
	if division == 0 {
		return vUnknown
	}
	if n, ok := names[division]; ok && n != "" {
		return n
	}

	return fmt.Sprintf("Division %d", division)
}
