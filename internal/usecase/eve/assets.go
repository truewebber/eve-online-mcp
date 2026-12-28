package eve

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/truewebber/eve-online-mcp/internal/j"
)

type AssetsListIn struct {
	Location       string  `json:"location,omitempty"        jsonschema:"Case-insensitive substring of a station or structure name, e.g. 'Jita' or 'Amarr VIII'. A trade hub's short name such as 'Jita 4-4' means exactly that station. Empty means every location."`
	MinValue       float64 `json:"min_value,omitempty"       jsonschema:"Hide locations holding less than this many ISK."`
	Limit          int     `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	Offset         int     `json:"offset,omitempty"          jsonschema:"Skip this many rows of the result before returning any. The result carries the total, so this is how you continue a long list."`
	Items          int     `json:"items,omitempty"           jsonschema:"Maximum items to list inside each location in detailed mode."`
	ResponseFormat string  `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type AssetsFindIn struct {
	Name           string `json:"name"                      jsonschema:"Case-insensitive substring of the item type name, e.g. 'Drake' or 'Tritanium'."`
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	Offset         int    `json:"offset,omitempty"          jsonschema:"Skip this many rows of the result before returning any. The result carries the total, so this is how you continue a long list."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type AssetsBlueprintsIn struct {
	Page           int    `json:"page,omitempty"            jsonschema:"Which page of results to fetch, starting at 1. The result says which page it is and how many exist. Only reach for page 2 if the user asked for more than page 1 showed."`
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type assetBucket struct {
	value float64
	units int
	types map[int]int
}

func eveAssetsList(ctx context.Context, a *actor, in AssetsListIn) (any, error) {
	if err := rejectUnknownFormat(in.ResponseFormat); err != nil {
		return nil, err
	}
	token, err := a.scopedCharacter(ctx, "esi-assets.read_assets.v1", fAssets)
	if err != nil {
		return nil, wrap("eveAssetsList", err)
	}
	cid := token.CharacterID
	result, err := a.ESI.GetAllPages(ctx, esiPath("characters", esiID(cid), "assets"), &cid, nil, pagesESI)
	if err != nil {
		return nil, wrap("eveAssetsList", err)
	}
	assets := j.Maps(result.Data)
	if len(assets) == 0 {
		return map[string]any{fCharacter: token.CharacterName, fLocations: []any{}, fNote: "This character holds no personal assets (corp hangars are separate).", fDataAge: result.StaleNote()}, nil
	}
	valued, err := valueAssets(ctx, a, cid, assets)
	if err != nil {
		return nil, wrap("eveAssetsList", err)
	}
	valued.location, err = locationAsked(ctx, a, in.Location)
	if err != nil {
		return nil, err
	}
	valued.minValue, valued.itemsN = in.MinValue, limitOr(in.Items, limitTopItems)

	return merge(assetsListAnswer(in, valued), map[string]any{fCharacter: token.CharacterName, fDataAge: result.StaleNote()}), nil
}

// valueAssets groups assets by the station or structure they sit in and prices and names them.
func valueAssets(ctx context.Context, a *actor, cid int, assets []map[string]any) (assetLocIn, error) {
	roots := rootLocations(assets)
	prices, err := a.Resolver.ReferencePrices(ctx)
	if err != nil {
		return assetLocIn{}, wrap("valueAssets", err)
	}
	typeNames, err := a.Resolver.Names(ctx, collectTypeIDs(assets), nil)
	if err != nil {
		return assetLocIn{}, wrap("valueAssets", err)
	}
	placeNames, err := a.Resolver.Names(ctx, valuesOf(roots), &cid)
	if err != nil {
		return assetLocIn{}, wrap("valueAssets", err)
	}

	return assetLocIn{
		buckets: assetBuckets(assets, roots, prices), placeNames: placeNames, typeNames: typeNames, prices: prices,
	}, nil
}

func assetsListAnswer(in AssetsListIn, valued assetLocIn) map[string]any {
	rows := assetLocationRows(valued)
	sort.Slice(rows, func(i, k int) bool { return j.Float(rows[i]["value_isk"]) > j.Float(rows[k]["value_isk"]) })
	paged := pageByOffset(rows, in.Offset, limitOr(in.Limit, limitShort), "Pass offset to continue, or filter with `location` / `min_value`.")
	total := 0.0
	for _, b := range valued.buckets {
		total += b.value
	}

	return merge(map[string]any{
		fTotalEstimatedValue: isk(total),
		"total_locations":    len(valued.buckets), "matching_locations": len(rows),
		fValuationBasis: valuationCCPAvg,
		fLocations:      project(paged.Rows, []string{fLocation, fValue, fDistinctTypes, fUnits}, concise(in.ResponseFormat)),
	}, paged.fields)
}

func assetBuckets(assets []map[string]any, roots map[int]int, prices map[int]map[string]float64) map[int]*assetBucket {
	buckets := map[int]*assetBucket{}
	for _, item := range assets {
		root, ok := roots[j.Int(item["item_id"])]
		if !ok {
			continue
		}
		qty := j.Int(item[fQuantity])
		if qty == 0 {
			qty = 1
		}
		b := buckets[root]
		if b == nil {
			b = &assetBucket{types: map[int]int{}}
			buckets[root] = b
		}
		tid := j.Int(item[fTypeID])
		b.value += unitPrice(prices, tid) * float64(qty)
		b.units += qty
		b.types[tid] += qty
	}

	return buckets
}

type assetLocIn struct {
	buckets               map[int]*assetBucket
	placeNames, typeNames map[int]string
	prices                map[int]map[string]float64
	location              askedLocation
	minValue              float64
	itemsN                int
}

func assetLocationRows(in assetLocIn) []map[string]any {
	var rows []map[string]any
	for placeID, b := range in.buckets {
		place := in.placeNames[placeID]
		if place == "" {
			place = fmt.Sprintf("Unknown #%d", placeID)
		}
		if !atAskedLocation(in.location, placeID, place) {
			continue
		}
		if b.value < in.minValue {
			continue
		}
		rows = append(rows, map[string]any{
			fLocation: place, fValue: isk(b.value), "value_isk": mathRound(b.value, decimalPlaces),
			fDistinctTypes: len(b.types), fUnits: b.units, "location_id": placeID, "top_items": topItemLines(b.types, in.typeNames, in.prices, in.itemsN),
		})
	}

	return rows
}

// askedLocation is the location filter of the asset lists: a trade hub keeps its station alone,
// any other text keeps the places whose name contains it.
type askedLocation struct {
	hub          *tradeHub
	nameContains string
}

func locationAsked(ctx context.Context, a *actor, text string) (askedLocation, error) {
	named, err := namedHub(ctx, a, text)
	if err != nil {
		return askedLocation{}, err
	}
	if named.found {
		return askedLocation{hub: &named.station.Hub, nameContains: ""}, nil
	}

	return askedLocation{hub: nil, nameContains: strings.ToLower(strings.TrimSpace(text))}, nil
}

func atAskedLocation(asked askedLocation, placeID int, place string) bool {
	if asked.hub != nil {
		return placeID == asked.hub.StationID
	}

	return asked.nameContains == "" || strings.Contains(strings.ToLower(place), asked.nameContains)
}

func topItemLines(types map[int]int, typeNames map[int]string, prices map[int]map[string]float64, itemsN int) []string {
	type kv struct{ t, q int }
	var top []kv
	for t, q := range types {
		top = append(top, kv{t, q})
	}
	sort.Slice(top, func(i, k int) bool {
		return lineValue(prices, top[i].t, top[i].q) > lineValue(prices, top[k].t, top[k].q)
	})
	if len(top) > itemsN {
		top = top[:itemsN]
	}
	topItems := make([]string, 0, len(top))
	for _, x := range top {
		topItems = append(topItems, fmt.Sprintf("%v x%d (~%s)", nameOr(typeNames, x.t), x.q, isk(unitPrice(prices, x.t)*float64(x.q))))
	}

	return topItems
}

func eveAssetsFind(ctx context.Context, a *actor, in AssetsFindIn) (any, error) {
	if err := rejectUnknownFormat(in.ResponseFormat); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, ValidationError{Field: "name", Invariant: invariantRequired}
	}
	token, err := a.scopedCharacter(ctx, "esi-assets.read_assets.v1", fAssets)
	if err != nil {
		return nil, wrap("eveAssetsFind", err)
	}
	cid := token.CharacterID
	result, err := a.ESI.GetAllPages(ctx, esiPath("characters", esiID(cid), "assets"), &cid, nil, pagesESI)
	if err != nil {
		return nil, wrap("eveAssetsFind", err)
	}
	items := j.Maps(result.Data)
	typeNames, err := a.Resolver.Names(ctx, collectTypeIDs(items), nil)
	if err != nil {
		return nil, wrap("eveAssetsFind", err)
	}
	matches := assetFindMatches(items, typeNames, in.Name)
	if len(matches) == 0 {
		return map[string]any{
			fCharacter: token.CharacterName, fQuery: in.Name, fMatches: []any{},
			fNote:    "Nothing matching in personal assets. Check the spelling with eve_universe_search, or the item may be in a corp hangar (eve_corp_assets_find).",
			fDataAge: result.StaleNote(),
		}, nil
	}
	found, err := placeAndPriceMatches(ctx, a, cid, assetFindInRows{matches: matches, roots: rootLocations(items), byID: itemsByID(items), typeNames: typeNames})
	if err != nil {
		return nil, wrap("eveAssetsFind", err)
	}

	return merge(assetsFindAnswer(in, assetFindRows(found)), map[string]any{fCharacter: token.CharacterName, fDataAge: result.StaleNote()}), nil
}

// placeAndPriceMatches names the stations and structures the matches sit in and reads the reference prices.
func placeAndPriceMatches(ctx context.Context, a *actor, cid int, found assetFindInRows) (assetFindInRows, error) {
	placeSet := map[int]struct{}{}
	for _, item := range found.matches {
		if root, ok := found.roots[j.Int(item["item_id"])]; ok {
			placeSet[root] = struct{}{}
		}
	}
	var err error
	found.placeNames, err = a.Resolver.Names(ctx, setToList(placeSet), &cid)
	if err != nil {
		return assetFindInRows{}, wrap("placeAndPriceMatches", err)
	}
	found.prices, err = a.Resolver.ReferencePrices(ctx)
	if err != nil {
		return assetFindInRows{}, wrap("placeAndPriceMatches", err)
	}

	return found, nil
}

func assetsFindAnswer(in AssetsFindIn, rows []map[string]any) map[string]any {
	sort.Slice(rows, func(i, k int) bool { return j.Int(rows[i][fQuantity]) > j.Int(rows[k][fQuantity]) })
	paged := pageByOffset(rows, in.Offset, limitOr(in.Limit, limitMedium), "")
	total := 0
	for _, r := range rows {
		total += j.Int(r[fQuantity])
	}

	return merge(map[string]any{
		fQuery: in.Name, "total_units": total, "total_stacks": len(rows),
		fMatches: project(paged.Rows, []string{fItem, fQuantity, fLocation, fEstimatedValue}, concise(in.ResponseFormat)),
	}, paged.fields)
}

func assetFindMatches(items []map[string]any, typeNames map[int]string, name string) []map[string]any {
	needle := strings.ToLower(strings.TrimSpace(name))
	var matches []map[string]any
	for _, i := range items {
		if strings.Contains(strings.ToLower(typeNames[j.Int(i[fTypeID])]), needle) {
			matches = append(matches, i)
		}
	}

	return matches
}

type assetFindInRows struct {
	matches               []map[string]any
	roots                 map[int]int
	byID                  map[int]map[string]any
	typeNames, placeNames map[int]string
	prices                map[int]map[string]float64
}

func assetFindRows(in assetFindInRows) []map[string]any {
	rows := make([]map[string]any, 0, len(in.matches))
	for _, item := range in.matches {
		root := in.roots[j.Int(item["item_id"])]
		container := in.byID[j.Int(item["location_id"])]
		qty := j.Int(item[fQuantity])
		if qty == 0 {
			qty = 1
		}
		var inside any
		if container != nil {
			inside = in.typeNames[j.Int(container[fTypeID])]
		}
		rows = append(rows, map[string]any{
			fItem: in.typeNames[j.Int(item[fTypeID])], fQuantity: qty,
			fLocation: nameOr(in.placeNames, root), fEstimatedValue: isk(unitPrice(in.prices, j.Int(item[fTypeID])) * float64(qty)),
			"inside": inside, "slot": item["location_flag"],
			"packaged": !j.Bool(item["is_singleton"]), "item_id": item["item_id"],
		})
	}

	return rows
}

func eveAssetsBlueprints(ctx context.Context, a *actor, in AssetsBlueprintsIn) (any, error) {
	if err := rejectUnknownFormat(in.ResponseFormat); err != nil {
		return nil, err
	}
	token, err := a.scopedCharacter(ctx, "esi-characters.read_blueprints.v1", fBlueprints)
	if err != nil {
		return nil, wrap("eveAssetsBlueprints", err)
	}
	cid := token.CharacterID
	result, err := a.ESI.Get(ctx, esiPath("characters", esiID(cid), "blueprints"), &cid, esiPageQuery(in.Page, nil), nil)
	if err != nil {
		return nil, wrap("eveAssetsBlueprints", err)
	}
	bps := j.Maps(result.Data)
	if len(bps) == 0 {
		return merge(map[string]any{fCharacter: token.CharacterName, fBlueprints: []any{}, fNote: "None owned.", fDataAge: result.StaleNote()}, pageByNumber(nil, in.Page, result.PageCount(), limitOr(in.Limit, limitLong)).fields), nil
	}
	named, err := typeAndPlaceNames(ctx, a, bps, cid)
	if err != nil {
		return nil, wrap("eveAssetsBlueprints", err)
	}
	listed := blueprintRows(bps, named.types, named.places)
	paged := pageByNumber(listed.rows, in.Page, result.PageCount(), limitOr(in.Limit, limitLong))

	return merge(map[string]any{
		fCharacter: token.CharacterName, "originals": listed.originals, "copies": listed.copies,
		fDataAge:    result.StaleNote(),
		fBlueprints: project(paged.Rows, []string{fBlueprint, fKind, fMaterialEfficiency, fTimeEfficiency, fRunsLeft}, concise(in.ResponseFormat)),
	}, paged.fields), nil
}

type itemNames struct {
	types, places map[int]string
}

// typeAndPlaceNames names the item types and the locations the rows carry; structures are named as the character sees them.
func typeAndPlaceNames(ctx context.Context, a *actor, rows []map[string]any, cid int) (itemNames, error) {
	placeIDs := make([]int, 0, len(rows))
	for _, row := range rows {
		placeIDs = append(placeIDs, j.Int(row["location_id"]))
	}
	types, err := a.Resolver.Names(ctx, collectTypeIDs(rows), nil)
	if err != nil {
		return itemNames{}, wrap("typeAndPlaceNames", err)
	}
	places, err := a.Resolver.Names(ctx, placeIDs, &cid)
	if err != nil {
		return itemNames{}, wrap("typeAndPlaceNames", err)
	}

	return itemNames{types: types, places: places}, nil
}

type blueprintList struct {
	rows              []map[string]any
	originals, copies int
}

// blueprintRows lists originals first, then copies, each by material efficiency.
func blueprintRows(bps []map[string]any, typeNames, placeNames map[int]string) blueprintList {
	var listed blueprintList
	for _, b := range bps {
		kind := vOriginal
		var runs any
		if j.Float(b["runs"]) == -1 {
			listed.originals++
		} else {
			kind = "copy"
			runs = b["runs"]
			listed.copies++
		}
		listed.rows = append(listed.rows, map[string]any{
			fBlueprint: typeNames[j.Int(b[fTypeID])], fKind: kind,
			fMaterialEfficiency: b[fMaterialEfficiency], fTimeEfficiency: b[fTimeEfficiency],
			fRunsLeft: runs, fLocation: nameOr(placeNames, j.Int(b["location_id"])),
			fQuantity: b[fQuantity],
		})
	}
	sort.Slice(listed.rows, func(i, k int) bool {
		if j.Str(listed.rows[i][fKind]) != j.Str(listed.rows[k][fKind]) {
			return j.Str(listed.rows[i][fKind]) == vOriginal
		}

		return j.Int(listed.rows[i][fMaterialEfficiency]) > j.Int(listed.rows[k][fMaterialEfficiency])
	})

	return listed
}

func valuesOf(m map[int]int) []int {
	seen := map[int]struct{}{}
	var out []int
	for _, v := range m {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}

	return out
}

func nameOr(names map[int]string, id int) string {
	if n, ok := names[id]; ok && n != "" {
		return n
	}

	return fmt.Sprintf("Unknown #%d", id)
}
